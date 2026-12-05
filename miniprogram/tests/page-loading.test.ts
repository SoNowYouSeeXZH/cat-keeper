import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'
import type { Pet } from '../src/types/api'

type Tab = 'home' | 'records' | 'street-cats' | 'mine'

interface TestData {
  loaded: boolean
  loading: boolean
  loadError: string
  [key: string]: unknown
}

interface TestPage {
  data: TestData
  setData(patch: Partial<TestData>): void
  [key: string]: unknown
}

const tabs: Tab[] = ['home', 'records', 'street-cats', 'mine']
const loaders = { home: '__load', records: '__init', 'street-cats': '__loadCats', mine: '__load' }
const srcDir = resolve(__dirname, '../../src')
const pet: Pet = {
  id: 42, name: '福仔', avatar_file_id: '', breed: '橘猫', gender: 'male',
  birthday: null, neutered: false, note: '', archived: false, created_at: '',
}
const record = {
  id: 10, pet_id: 42, type: 'weight', occurred_on: '2026-12-04', title: '称重',
  weight_grams: 4800, cost_cents: null, hospital: '', note: '', photos: [], created_by: 1, created_at: '',
}
const streetCat = { id: 7, nickname: '小橘', location: '楼下', foundDate: '2026-12-04', description: '', photo: '' }

function deferred<T>() {
  let resolveTask!: (value: T) => void
  let rejectTask!: (err: unknown) => void
  const promise = new Promise<T>((resolveValue, rejectValue) => {
    resolveTask = resolveValue
    rejectTask = rejectValue
  })
  return { promise, resolve: resolveTask, reject: rejectTask }
}

async function run(page: TestPage, name: string, ...args: unknown[]): Promise<void> {
  const handler = page[name]
  assert.equal(typeof handler, 'function', `页面缺少 ${name}`)
  if (typeof handler === 'function') await handler.apply(page, args)
}

async function flush() {
  for (let i = 0; i < 15; i++) await Promise.resolve()
}

// 页面测试调用真实生命周期/加载方法，API 用本地替身，不会清库或访问云端。
function createPage(tab: Tab, apiOverrides: Record<string, unknown> = {}, streetRequest?: (method: string, path: string) => Promise<unknown>) {
  let definition!: Omit<TestPage, 'setData'>
  const errors: unknown[] = []
  const badgeCounts: number[] = []
  const api = Object.assign({
    me: async () => ({ user_id: 1, role: 'owner', display_name: '家人', household: { id: 1, name: '我的家' } }),
    listPets: async () => [pet],
    household: async () => ({ id: 1, name: '我的家', members: [] }),
    unreadMessages: async () => 0,
    listReminders: async () => [],
    listRecords: async () => ({ items: [record], next_cursor: '' }),
    weights: async () => [],
    stats: async () => null,
    subscription: async () => null,
  }, apiOverrides)
  const ui = {
    showError: (err: unknown) => errors.push(err),
    showSuccess: () => undefined,
    pickCurrentPet: (pets: Pet[]) => pets[0] || null,
    hintLearned: () => false,
    profilePrompted: () => true,
    getCurrentPetId: () => 0,
    setCurrentPetId: () => undefined,
    initialOf: (name: string) => name.slice(0, 1),
  }
  const modules: Record<string, unknown> = {
    '../../config': { config: { devMode: false, reminderTemplateId: 'test-template' } },
    '../../utils/api': { api },
    '../../utils/ui': ui,
    '@/utils/ui': ui,
    '../../utils/request': { ApiError: Error, devOpenId: () => '', ensureSession: async () => undefined },
    '@/utils/request': { ApiError: Error, request: streetRequest || (async () => ({ cats: [streetCat], total: 1 })) },
    '../../utils/badge': {
      refreshBadges: async () => null, setTodoBadge: () => undefined,
      setUnreadBadge: (count: number) => badgeCounts.push(count),
    },
    '../../utils/date': {
      today: () => '2026-12-04', greeting: () => '你好', addDays: () => '2027-01-03',
      dateBlock: () => ({ day: 4 }), monthLabel: () => '2026年12月',
      formatDate: () => '12月4日',
    },
    '@/utils/date': { today: () => '2026-12-04' },
    '../../utils/format': {
      RECORD_TYPES: [], typeIcon: (type: string) => type, typeLabel: (type: string) => type,
      genderLabel: () => '弟弟', gramsToKg: (grams: number) => String(grams / 1000),
    },
    '../../utils/record': {},
    '../../utils/reminder': { toReminderItem: (item: unknown) => item },
    '../../utils/theme': { petTitleColor: () => '#000000', theme: {} },
    '../../utils/tips': { buildTips: () => [], dailyTipIndex: () => 0 },
    '../../utils/upload': { displayImages: async (images: string[]) => images },
    '@/utils/upload': {},
    '../../utils/subscribe': {},
  }
  const source = readFileSync(resolve(srcDir, `pages/${tab}/index.ts`), 'utf8')
  const compiled = transpileModule(source, {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText
  runInNewContext(compiled, {
    exports: {},
    console: { error: (...args: unknown[]) => errors.push(args), warn: () => undefined },
    wx: {
      stopPullDownRefresh: () => undefined, showToast: (message: unknown) => errors.push(message),
      showModal: async () => ({ confirm: true }),
    },
    Page(options: Omit<TestPage, 'setData'>) { definition = options },
    require(id: string): unknown {
      if (Object.prototype.hasOwnProperty.call(modules, id)) return modules[id]
      throw new Error(`测试不支持的依赖：${id}`)
    },
  })
  assert.ok(definition?.data)
  const data = JSON.parse(JSON.stringify(definition.data)) as TestData
  const page: TestPage = Object.assign({}, definition, {
    data,
    setData(patch: Partial<TestData>) { Object.assign(data, patch) },
  })
  return { page, api, errors, badgeCounts }
}

describe('四个主页面的加载状态闭环', () => {
  for (const tab of tabs) {
    it(`${tab} 首次进入及慢响应期间显示骨架，成功后显示内容`, async () => {
      const slow = deferred<unknown>()
      const { page } = createPage(tab, { listPets: () => slow.promise }, () => slow.promise)
      assert.equal(page.data.loaded, false)
      assert.equal(page.data.loading, true, '页面注册时就要显示骨架，不等请求返回')
      const task = run(page, loaders[tab])
      await flush()
      assert.equal(page.data.loaded, false)
      assert.equal(page.data.loading, true)
      slow.resolve(tab === 'street-cats' ? { cats: [streetCat], total: 1 } : [pet])
      await task
      assert.equal(page.data.loaded, true)
      assert.equal(page.data.loading, false)
      assert.equal(page.data.loadError, '')
    })

    it(`${tab} 首次失败退出骨架、显示错误，真实重试方法可恢复`, async () => {
      let failing = true
      const list = async () => {
        if (failing) throw new Error('连接超时')
        return [pet]
      }
      const { page } = createPage(tab, { listPets: list }, async () => {
        if (failing) throw new Error('连接超时')
        return { cats: [streetCat], total: 1 }
      })
      await run(page, loaders[tab])
      assert.equal(page.data.loading, false)
      assert.equal(page.data.loaded, false, '错误不能伪装成成功空列表')
      assert.ok(page.data.loadError)
      failing = false
      await run(page, '__onRetry')
      assert.equal(page.data.loaded, true)
      assert.equal(page.data.loading, false)
      assert.equal(page.data.loadError, '')
    })

    it(`${tab} 后台刷新失败保留已有内容，不退回首屏骨架`, async () => {
      let failing = false
      const { page } = createPage(tab, { listPets: async () => {
        if (failing) throw new Error('暂时不可用')
        return [pet]
      } }, async () => {
        if (failing) throw new Error('暂时不可用')
        return { cats: [streetCat], total: 1 }
      })
      await run(page, loaders[tab])
      const snapshot = JSON.stringify({
        current: page.data.current, currentPet: page.data.currentPet, groups: page.data.groups,
        cats: page.data.cats, householdName: page.data.householdName,
      })
      failing = true
      await run(page, loaders[tab])
      assert.equal(page.data.loaded, true)
      assert.equal(page.data.loading, false)
      assert.equal(JSON.stringify({
        current: page.data.current, currentPet: page.data.currentPet, groups: page.data.groups,
        cats: page.data.cats, householdName: page.data.householdName,
      }), snapshot)
    })

    it(`${tab} 成功空数据退出骨架，不留下错误态`, async () => {
      const { page } = createPage(tab, { listPets: async () => [] }, async () => ({ cats: [], total: 0 }))
      await run(page, loaders[tab])
      assert.equal(page.data.loaded, true)
      assert.equal(page.data.loading, false)
      assert.equal(page.data.loadError, '')
    })

    it(`${tab} 成功加载过的空数据在刷新失败后仍是有效旧内容`, async () => {
      let failing = false
      const { page } = createPage(tab, { listPets: async () => {
        if (failing) throw new Error('刷新超时')
        return []
      } }, async () => {
        if (failing) throw new Error('刷新超时')
        return { cats: [], total: 0 }
      })
      await run(page, loaders[tab])
      failing = true
      await run(page, loaders[tab])
      assert.equal(page.data.loaded, true)
      assert.equal(page.data.loading, false)
      assert.ok(page.data.loadError)
      if (tab !== 'mine') {
        const wxml = readFileSync(resolve(srcDir, `pages/${tab}/index.wxml`), 'utf8')
        // loaded 只在成功后为真，刷新失败不应又把之前的成功空态藏起来。
        const emptyTag = wxml.match(/<(?:block|view)\b[^>]*wx:if="{{loaded && [^"]*(?:length === 0|!currentPet)[^"]*"[^>]*>/)?.[0]
        assert.ok(emptyTag)
        assert.equal(emptyTag.includes('!loadError'), false)
      }
    })

    it(`${tab} 页面销毁后迟到的成功响应不再写入视图`, async () => {
      const slow = deferred<unknown>()
      const { page } = createPage(tab, { listPets: () => slow.promise }, () => slow.promise)
      const task = run(page, loaders[tab])
      await flush()
      await run(page, 'onUnload')
      const snapshot = JSON.stringify(page.data)
      slow.resolve(tab === 'street-cats' ? { cats: [streetCat], total: 1 } : [pet])
      await task
      assert.equal(JSON.stringify(page.data), snapshot)
    })
  }

  it('首页的附加必要请求失败时能重试，不显示误导性的空提醒', async () => {
    let failing = true
    const { page } = createPage('home', { listReminders: async () => {
      if (failing) throw new Error('提醒加载失败')
      return []
    } })
    await run(page, '__load')
    assert.equal(page.data.loaded, false)
    assert.equal(page.data.loading, false)
    assert.ok(page.data.loadError)
    failing = false
    await run(page, '__onRetry')
    assert.equal(page.data.loaded, true)
  })

  it('记录切换筛选失败时退出加载，重试不重置选中的筛选', async () => {
    let failing = false
    const { page } = createPage('records', { listRecords: async () => {
      if (failing) throw new Error('记录加载失败')
      return { items: [record], next_cursor: '' }
    } })
    await run(page, '__init')
    page.setData({ filterType: 'weight' })
    failing = true
    await run(page, '__reload', true)
    assert.equal(page.data.loaded, false)
    assert.equal(page.data.loading, false)
    assert.ok(page.data.loadError)
    failing = false
    await run(page, '__onRetry')
    assert.equal(page.data.filterType, 'weight')
    assert.equal(page.data.loaded, true)
    assert.equal(page.data.total, 1)
  })

  it('记录下一页失败保留旧条目和 cursor，重试只重新加载下一页', async () => {
    let failing = true
    const cursors: unknown[] = []
    const { page } = createPage('records', { listRecords: async (_id: number, options: { cursor?: string }) => {
      cursors.push(options.cursor)
      if (!options.cursor) return { items: [record], next_cursor: 'next-page' }
      if (failing) throw new Error('下一页超时')
      return { items: [{ ...record, id: 11 }], next_cursor: '' }
    } })
    await run(page, '__init')
    const groups = JSON.stringify(page.data.groups)
    await run(page, '__loadMore')
    assert.equal(page.data.loaded, true)
    assert.equal(page.data.loading, false)
    assert.equal(page.data.cursor, 'next-page')
    assert.equal(JSON.stringify(page.data.groups), groups)
    assert.ok(page.data.loadError)
    failing = false
    await run(page, '__onRetry')
    assert.equal(page.data.total, 2)
    assert.equal(page.data.cursor, '')
    assert.equal(page.data.loadError, '')
    assert.deepEqual(cursors, [undefined, 'next-page', 'next-page'])
  })

  it('首页统计接口失败不会阻塞核心内容', async () => {
    const { page } = createPage('home', { stats: async () => { throw new Error('统计不可用') } })
    await run(page, '__load')
    assert.equal(page.data.loaded, true)
    assert.equal(page.data.loadError, '')
    assert.equal((page.data.current as { id: number }).id, pet.id)
  })

  it('我的附加接口失败保留旧额度和未读数，不阻塞家庭信息', async () => {
    const credit = { enabled: true, remaining: 3 }
    const { page, badgeCounts } = createPage('mine', {
      subscription: async () => { throw new Error('额度不可用') },
      unreadMessages: async () => { throw new Error('角标不可用') },
    })
    page.setData({ unread: 5, unreadKnown: true, credit })
    await run(page, '__load')
    assert.equal(page.data.loaded, true)
    assert.equal(page.data.householdName, '我的家')
    assert.equal(page.data.unread, 5)
    assert.equal(page.data.unreadKnown, true)
    assert.equal(page.data.unreadError, true)
    assert.deepEqual(badgeCounts, [], '查询失败不能更新角标')
    assert.deepEqual(JSON.parse(JSON.stringify(page.data.credit)), credit)
    assert.equal(page.data.loadError, '')
  })

  it('我的首次未读查询失败显示未知且可重试，不会清掉已有角标', async () => {
    let failing = true
    const { page, badgeCounts } = createPage('mine', { unreadMessages: async () => {
      if (failing) throw new Error('消息不可用')
      return 2
    } })
    await run(page, '__load')
    assert.equal(page.data.loaded, true)
    assert.equal(page.data.unreadKnown, false)
    assert.equal(page.data.unreadError, true)
    assert.deepEqual(badgeCounts, [])
    const wxml = readFileSync(resolve(srcDir, 'pages/mine/index.wxml'), 'utf8')
    assert.ok(wxml.includes('wx:elif="{{unreadKnown}}"'))
    assert.ok(wxml.includes('catchtap="__onRetry"'))
    failing = false
    await run(page, '__onRetry')
    assert.equal(page.data.unreadKnown, true)
    assert.equal(page.data.unreadError, false)
    assert.equal(page.data.unread, 2)
    assert.deepEqual(badgeCounts, [2])
  })

  for (const action of ['save', 'delete'] as const) {
    for (const succeeds of [true, false]) {
      it(`街猫${action}在页面关闭后${succeeds ? '成功' : '失败'}，不再刷新或弹提示`, async () => {
        const slow = deferred<unknown>()
        let reads = 0
        const { page, errors } = createPage('street-cats', {}, (method) => {
          if (method === 'GET') { reads++; return Promise.resolve({ cats: [], total: 0 }) }
          return slow.promise
        })
        page.setData({ form: { nickname: '', location: '楼下', date: '2026-12-04', description: '', photo: '' } })
        const task = action === 'save' ? run(page, '__onSave')
          : run(page, '__onDelete', { currentTarget: { dataset: { id: 7 } } })
        await flush()
        await run(page, 'onUnload')
        const snapshot = JSON.stringify(page.data)
        if (succeeds) slow.resolve({})
        else slow.reject(new Error('操作失败'))
        await task
        assert.equal(reads, 0)
        assert.equal(JSON.stringify(page.data), snapshot)
        assert.deepEqual(errors, [])
        await run(page, '__loadCats')
        assert.equal(reads, 0, '销毁后不能由新入口重新加载')
      })
    }
  }

  it('街猫首进仅 onShow 加载，等待期间点重试不重复发送请求', async () => {
    const slow = deferred<unknown>()
    let calls = 0
    const { page } = createPage('street-cats', {}, () => { calls++; return slow.promise })
    assert.equal(page.onLoad, undefined, '不同时从 onLoad 和 onShow 重复加载')
    await run(page, 'onShow')
    await run(page, '__onRetry')
    assert.equal(calls, 1)
    slow.resolve({ cats: [streetCat], total: 1 })
    await flush()
    assert.equal(page.data.loaded, true)
    assert.equal((page.data.cats as unknown[]).length, 1)
  })

  for (const tab of ['home', 'records', 'mine'] as const) {
    it(`${tab} 旧初始化失败晚到时不能覆盖新加载的成功状态`, async () => {
      const stale = deferred<unknown>()
      let calls = 0
      const { page } = createPage(tab, { listPets: () => ++calls === 1 ? stale.promise : Promise.resolve([pet]) })
      const first = run(page, loaders[tab])
      await flush()
      await run(page, loaders[tab])
      stale.reject(new Error('旧请求超时'))
      await first
      assert.equal(page.data.loaded, true)
      assert.equal(page.data.loading, false)
      assert.equal(page.data.loadError, '')
    })
  }
})

describe('骨架组件和真实模板绑定', () => {
  for (const tab of tabs) {
    it(`${tab} 注册并渲染 page-state，重试绑定有效`, () => {
      const json = JSON.parse(readFileSync(resolve(srcDir, `pages/${tab}/index.json`), 'utf8')) as {
        usingComponents: Record<string, string>
      }
      assert.ok(json.usingComponents['page-state'])
      const wxml = readFileSync(resolve(srcDir, `pages/${tab}/index.wxml`), 'utf8')
      const tags = wxml.match(/<page-state\b[\s\S]*?\/>/g) || []
      assert.ok(tags.length > 0)
      assert.ok(tags.some((tag) => /loading="{{loading(?: && !loaded)?}}"/.test(tag)))
      assert.ok(tags.every((tag) => /bind:?retry="__onRetry"/.test(tag)))
      const { page } = createPage(tab)
      assert.equal(typeof page.__onRetry, 'function')
    })
  }

  it('page-state 骨架与失败分支互斥，重试按钮发送 retry 事件', () => {
    const wxml = readFileSync(resolve(srcDir, 'components/page-state/index.wxml'), 'utf8')
    assert.match(wxml, /wx:if="{{loading}}"/)
    assert.match(wxml, /wx:elif="{{error}}"/)
    const events: string[] = []
    let definition!: { methods: Record<string, () => void> }
    const compiled = transpileModule(readFileSync(resolve(srcDir, 'components/page-state/index.ts'), 'utf8'), {
      compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
    }).outputText
    runInNewContext(compiled, {
      Component(options: typeof definition) { definition = options },
      exports: {},
    })
    const handlerName = wxml.match(/bindtap="([^"]+)"/)?.[1]
    assert.ok(handlerName)
    definition.methods[handlerName].call({ data: { loading: false }, triggerEvent: (name: string) => events.push(name) })
    assert.deepEqual(events, ['retry'])
  })

  it('街猫列表展示后，编辑、删除和图片预览绑定真实方法与正确日期字段', () => {
    const wxml = readFileSync(resolve(srcDir, 'pages/street-cats/index.wxml'), 'utf8')
    const { page } = createPage('street-cats')
    for (const handler of ['__onCardTap', '__onDelete', '__onPhotoTap']) {
      assert.ok(wxml.includes(`="${handler}"`))
      assert.equal(typeof page[handler], 'function')
    }
    assert.ok(wxml.includes('{{item.foundDate}}'))
    assert.ok(wxml.includes('data-url="{{item.photo}}"'))
  })
})
