// 核心流程的界面自动化测试，按真实使用顺序走一遍：
// 第一次进来设称呼 → 建猫（首页提示生日）→ 记驱虫并设下次提醒 → 完成提醒 → 记就诊（常去的医院）
// → 猫咪档案的花费 → 首页小发现 → 记一笔带照片（长按照片保存）→ 长按记录删除 → 邀请家人加入。
// 运行：npm run e2e（准备工作见 README「界面自动化测试」）。
const assert = require('node:assert/strict')
const { after, before, test } = require('node:test')
const h = require('./helpers')

// 每次运行用新的身份：在测试库里从一个空家庭开始，不用清库
const run = Date.now().toString(36)
const OWNER = `e2e-owner-${run}`
const MOM = `e2e-mom-${run}`

let server
let mp // miniProgram 对象，用来控制开发者工具里的小程序
let restoreStorage
const exceptions = [] // 页面脚本报的错，最后一步检查为空

before(async () => {
  server = await h.startServer()
  mp = await h.launchMiniProgram()
  mp.on('exception', (err) => exceptions.push(err.message))
  restoreStorage = await h.saveStorage(mp, ['currentPetId', 'profilePrompted', 'learnedHints'])
  // 长按提示「用过一次就不再显示」记在这台设备上，不分用户：先清掉，测试从没长按过的状态开始，跑完再恢复
  await mp.callWxMethod('removeStorageSync', 'learnedHints')
  await h.useIdentity(mp, OWNER)
})

after(async () => {
  if (mp) {
    // 把替换过的接口和本地缓存恢复原样，开发者工具里的小程序回到你平时用的状态
    await h.restoreWx(mp)
    if (restoreStorage) await restoreStorage()
    await mp.reLaunch('/pages/home/index')
    mp.disconnect() // 只断开连接，不关开发者工具
  }
  if (server) server.kill()
})

test('核心流程', async (t) => {
  let petId = 0

  await t.test('第一次进来：首页请设置称呼，保存后问候语带上称呼', async () => {
    const page = await mp.reLaunch('/pages/home/index')
    await h.waitUntil(() => page.data('profilePrompt'), '称呼弹窗')
    // 弹窗是自定义组件，按 id 拿到组件，再用 element.$ 查组件里面的元素
    const sheet = await page.$('#profile-sheet')
    const input = await sheet.$('input')
    await input.input('爸爸')
    // 自动化的 tap 只触发绑定的点击事件，不会让 form-type="submit" 的按钮提交表单，
    // 所以直接触发表单的 submit 事件，带上输入框里现在的值（和真机上点「保存」拿到的一样）
    await (await sheet.$('form')).trigger('submit', { value: { name: await input.value() } })
    await h.waitUntil(async () => (await page.data('greetingText')).endsWith('，爸爸'), '问候语带上称呼')
    assert.equal(await page.data('profilePrompt'), false)
  })

  await t.test('添加第一只猫：两天后满 2 岁，首页提示生日', async () => {
    const home = await mp.currentPage()
    await (await home.$('.btn--primary')).tap() // 空状态里的「添加第一只猫」
    const edit = await h.waitForPage(mp, 'pages/pet-edit/index')
    await (await h.inputByLabel(edit, '名字')).input('团子')
    await (await edit.$('picker')).trigger('change', { value: h.dateAfter(2, -2) })
    await (await edit.$('.btn--primary')).tap()
    const page = await h.waitForPage(mp, 'pages/home/index')
    const current = await h.waitUntil(async () => {
      const c = await page.data('current')
      return c && c.name === '团子' ? c : null
    }, '首页显示新建的猫')
    petId = current.id
    assert.deepEqual((await page.data('birthdays')).map((b) => b.text), ['再过 2 天，团子就 2 岁了'])
  })

  // 从首页真实点击，检查没有冒泡多开一层档案页；只查看后返回，不改变后续测试的猫咪资料。
  for (const [label, className, field, fieldLabel] of [
    ['年龄', 'page-home__age-stat', 'birthday', '生日'],
    ['绝育', 'page-home__neutered-stat', 'neutered', '已绝育'],
  ]) {
    await t.test(`主卡${label}：直接进入当前猫咪的编辑页并高亮对应字段`, async () => {
      const pet = await h.apiCall(OWNER, 'GET', `/pets/${petId}`)
      const home = await h.waitForPage(mp, 'pages/home/index')
      const stackBefore = (await mp.pageStack()).map((page) => page.path)
      await (await home.$(`.${className}`)).tap()
      const edit = await h.waitForPage(mp, 'pages/pet-edit/index')
      await h.waitUntil(async () => (await edit.data('petId')) === petId && !(await edit.data('loading')), '猫咪资料预填')
      assert.equal(await edit.data('loadFailed'), false)
      assert.equal(await edit.data('focusField'), field)
      assert.deepEqual((await mp.pageStack()).map((page) => page.path), stackBefore.concat(['pages/pet-edit/index']))
      const focused = await edit.$('.page-pet-edit__field--focused')
      assert.ok(focused, '目标字段应高亮')
      assert.equal(await (await focused.$('.cell__label')).text(), fieldLabel)
      assert.deepEqual(await edit.data('form'), {
        name: pet.name, breed: pet.breed, gender: pet.gender,
        birthday: pet.birthday || '', neutered: pet.neutered, note: pet.note,
      })
      await mp.navigateBack()
      await h.waitForPage(mp, 'pages/home/index')
      assert.deepEqual((await mp.pageStack()).map((page) => page.path), stackBefore)
      assert.deepEqual(await h.apiCall(OWNER, 'GET', `/pets/${petId}`), pet, '未保存就返回不应修改资料')
    })
  }

  await t.test('记一笔体内驱虫：填花费、把下次提醒改到 10 天后，首页「待办提醒」出现这条', async () => {
    const home = await mp.currentPage()
    await (await home.$('.page-home__quick-item')).tap() // 快捷记录的第一个是「驱虫」
    const edit = await h.waitForPage(mp, 'pages/record-edit/index')
    assert.equal(await edit.data('form.type'), 'deworm_internal')
    assert.equal(await edit.data('next.enabled'), true) // 驱虫默认打开下次提醒
    await (await h.inputByLabel(edit, '花费(元)')).input('88')
    const pickers = await edit.$$('picker') // 第一个是记录日期，最后一个是提醒日期
    await pickers[pickers.length - 1].trigger('change', { value: h.dateAfter(10) })
    await (await edit.$('.btn--primary')).tap()
    const page = await h.waitForPage(mp, 'pages/home/index')
    await h.waitUntil(async () => (await page.data('reminders')).length === 1, '首页出现 10 天后的提醒')
    assert.equal((await page.data('recent'))[0].title, '体内驱虫')
  })

  await t.test('完成提醒：点提醒选「完成（记一笔）」，保存后提醒变成已完成', async () => {
    const home = await mp.currentPage()
    const reminder = (await home.data('reminders'))[0]
    await h.answerActionSheet(mp, 0)
    // 「今天要做」是空的，页面上第一行就是「待办提醒」里的这条
    await (await home.$('.page-home__row')).tap()
    const edit = await h.waitForPage(mp, 'pages/record-edit/index')
    assert.equal(await edit.data('reminderId'), reminder.id)
    await (await edit.$('.btn--primary')).tap()
    const page = await h.waitForPage(mp, 'pages/home/index')
    // 这次记录又自动建了 3 个月后的下次提醒，不在首页 30 天的范围里
    await h.waitUntil(async () => (await page.data('reminders')).length === 0, '首页的这条提醒消失')
    const done = await h.apiCall(OWNER, 'GET', `/reminders/${reminder.id}`)
    assert.equal(done.status, 'done')
  })

  await t.test('记一笔就诊：填医院和花费；再记一笔时，医院出现在「常去的医院」里', async () => {
    let edit = await mp.navigateTo(`/pages/record-edit/index?petId=${petId}&type=visit`)
    await h.waitUntil(() => edit.data('showHospital'), '就诊显示医院一栏')
    await (await h.inputByLabel(edit, '医院')).input('安安宠物医院')
    await (await h.inputByLabel(edit, '花费(元)')).input('268')
    await (await edit.$('.btn--primary')).tap()
    await h.waitForPage(mp, 'pages/home/index')

    edit = await mp.navigateTo(`/pages/record-edit/index?petId=${petId}&type=visit`)
    await h.waitUntil(async () => (await edit.data('hospitals')).length > 0, '常去的医院')
    assert.deepEqual(await edit.data('hospitals'), ['安安宠物医院'])
    await (await edit.$('.chip')).tap()
    // 点击之后页面数据是异步更新的，要等一下再看
    await h.waitUntil(async () => (await edit.data('form.hospital')) === '安安宠物医院', '点常去的医院填进输入框')
    await mp.navigateBack()
  })

  await t.test('猫咪档案：花费卡片汇总今年的两笔花费，金额高的在前', async () => {
    const page = await mp.navigateTo(`/pages/pet-detail/index?id=${petId}`)
    const cost = await h.waitUntil(() => page.data('cost'), '花费卡片')
    assert.equal(cost.totalText, '¥356')
    assert.deepEqual(cost.rows.map((r) => r.label), ['就诊', '体内驱虫'])
    await mp.navigateBack()
  })

  await t.test('首页小发现：有今天就诊、记了几笔这些句子，点一下换下一条', async () => {
    const home = await h.waitForPage(mp, 'pages/home/index')
    // 回到首页会重新加载，等「小发现」里出现今天就诊的那句
    const tips = await h.waitUntil(async () => {
      const list = await home.data('tips')
      return list.indexOf('团子今天看过病，这几天多留意它的状态') >= 0 ? list : null
    }, '小发现里有今天就诊的那句')
    // 到这里爸爸记了 3 笔：驱虫、完成提醒时的驱虫、就诊
    assert.ok(tips.indexOf('你已经给团子记了 3 笔，是个称职的铲屎官') >= 0, `小发现：${tips.join(' / ')}`)
    const before = await home.data('tipIndex')
    await (await home.$('.page-home__tip')).tap()
    await h.waitUntil(async () => (await home.data('tipIndex')) === (before + 1) % tips.length, '点一下换下一条')
  })

  await t.test('记一笔称重并加一张照片：照片传到测试后端，记录详情里能看到', async () => {
    await h.mockChooseImage(mp)
    const home = await h.waitForPage(mp, 'pages/home/index')
    await (await home.$('.page-home__weight-stat')).tap()
    const edit = await h.waitForPage(mp, 'pages/record-edit/index')
    assert.equal(await edit.data('petId'), petId)
    assert.equal(await edit.data('form.type'), 'weight')
    await (await h.inputByLabel(edit, '体重(公斤)')).input('4.5')
    await (await edit.$('.page-record-edit__photo--add')).tap()
    await h.waitUntil(async () => (await edit.data('photos')).length === 1, '选好的照片出现在表单里')
    await (await edit.$('.btn--primary')).tap()
    await h.waitForPage(mp, 'pages/home/index')

    // 保存时照片传到了测试后端：记录里是能直接打开的地址，不登录也能看
    const page = await h.apiCall(OWNER, 'GET', `/pets/${petId}/records?type=weight&limit=1`)
    const photo = page.items[0].photos[0]
    assert.match(photo, /^http:\/\/127\.0\.0\.1:\d+\/files\/records\/[0-9a-f]{32}\.(jpg|png)$/)
    const res = await h.fetchHead(photo)
    assert.equal(res.status, 200)
    assert.match(res.type, /^image\//)

    const detail = await mp.navigateTo(`/pages/record-detail/index?id=${page.items[0].id}`)
    const record = await h.waitUntil(() => detail.data('record'), '记录详情')
    assert.deepEqual(record.photos, [photo])

    // 长按照片：菜单里选「保存到手机」。真的保存会弹出系统的保存窗口，这里换成只记下要保存的文件
    assert.equal(await detail.data('photoHint'), true)
    await mp.evaluate(() => {
      getApp().__e2eSavedPhoto = '' // 小程序没重启的话，上次运行留下的值还在，先清掉
    })
    await mp.mockWxMethod('saveImageToPhotosAlbum', function (options) {
      getApp().__e2eSavedPhoto = options.filePath
      return { errMsg: 'saveImageToPhotosAlbum:ok' }
    })
    await h.answerActionSheet(mp, 0)
    await (await detail.$('.page-record-detail__photo')).longpress()
    await h.waitUntil(() => mp.evaluate(() => getApp().__e2eSavedPhoto), '长按照片保存到相册')
    assert.equal(await detail.data('photoHint'), false, '长按过一次，提示就不再显示')
    await mp.navigateBack()
  })

  await t.test('长按记录：弹出编辑 / 删除，选删除并确认后列表少一条；长按过一次提示就不再显示', async () => {
    const page = await mp.switchTab('/pages/records/index')
    await h.waitUntil(async () => (await page.data('total')) > 0, '记录列表')
    assert.equal(await page.data('recordHint'), true)
    const before = await page.data('total')
    await h.answerActionSheet(mp, 1) // 「删除」
    await h.answerModal(mp, true) // 确认删除
    await (await page.$('.page-records__item')).longpress()
    await h.waitUntil(async () => (await page.data('total')) === before - 1, '删掉一条记录')
    assert.equal(await page.data('recordHint'), false)
    await mp.restoreWxMethod('showModal')
  })

  await t.test('邀请家人：妈妈用邀请加入后能看到团子，「我的」页有两位家人', async () => {
    // 分享卡片要在真机上点，测试里直接调接口生成邀请，再以妈妈的身份打开邀请页
    const invite = await h.apiCall(OWNER, 'POST', '/household/invites')
    await h.useIdentity(mp, MOM)
    const page = await mp.reLaunch(`/pages/invite/index?token=${invite.token}`)
    await h.waitUntil(async () => (await page.data('status')) === 'valid', '邀请预览')
    assert.equal(await page.data('inviterName'), '爸爸')
    await (await page.$('.btn--primary')).tap() // 加入家庭
    const home = await h.waitForPage(mp, 'pages/home/index')
    await h.waitUntil(async () => {
      const c = await home.data('current')
      return c && c.name === '团子'
    }, '妈妈的首页显示团子')
    // 妈妈第一次进来也会被问称呼，这次点「以后再说」
    await h.waitUntil(() => home.data('profilePrompt'), '妈妈的称呼弹窗')
    await (await (await home.$('#profile-sheet')).$('.btn--plain')).tap()
    await h.waitUntil(async () => (await home.data('profilePrompt')) === false, '关掉称呼弹窗')

    await h.useIdentity(mp, OWNER)
    const mine = await mp.switchTab('/pages/mine/index')
    await h.waitUntil(async () => (await mine.data('members')).length === 2, '「我的」页有两位家人')
  })

  await t.test('整个过程中页面脚本没有报错', () => {
    assert.deepEqual(exceptions, [])
  })
})
