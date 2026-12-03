import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'

import type { Pet, PetInput } from '../src/types/api'
import type { PageCustom as HomeCustom, PageData as HomeData } from '../src/pages/home/index.type'
import type { PageCustom as EditCustom, PageData as EditData } from '../src/pages/pet-edit/index.type'

type HomePage = WechatMiniprogram.Page.Instance<HomeData, HomeCustom>
type EditPage = WechatMiniprogram.Page.Instance<EditData, EditCustom>

const pagesDir = resolve(__dirname, '../../src/pages')
const homeWxml = readFileSync(resolve(pagesDir, 'home/index.wxml'), 'utf8')
const editWxml = readFileSync(resolve(pagesDir, 'pet-edit/index.wxml'), 'utf8')
const testDate = '2026-12-02'
const pet: Pet = {
  id: 42,
  name: '福仔',
  avatar_file_id: 'cloud://test-avatar',
  breed: '橘猫',
  gender: 'male',
  birthday: '2024-06-01',
  neutered: false,
  note: '只吃原来的猫粮',
  archived: false,
  created_at: '',
}

// 执行真实页面脚本，但只注入本地替身；不运行页面请求或碰到云端数据。
function loadPage<D extends WechatMiniprogram.Page.DataOption, C extends WechatMiniprogram.Page.CustomOption>(
  name: string,
  modules: Record<string, unknown>,
  sandbox: Record<string, unknown>,
): WechatMiniprogram.Page.Options<D, C> {
  const definitions: WechatMiniprogram.Page.Options<D, C>[] = []
  const source = readFileSync(resolve(pagesDir, `${name}/index.ts`), 'utf8')
  const compiled = transpileModule(source, {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText
  runInNewContext(compiled, {
    ...sandbox,
    exports: {},
    Page(options: WechatMiniprogram.Page.Options<D, C>) {
      definitions.push(options)
    },
    require(id: string): unknown {
      if (Object.prototype.hasOwnProperty.call(modules, id)) return modules[id]
      throw new Error(`测试不支持的依赖：${id}`)
    },
  })
  assert.ok(definitions[0]?.data)
  return definitions[0]
}

function createHome() {
  const urls: string[] = []
  // 首页的其他功能不参与点击测试；真正执行的是页面里的导航方法。
  const modules: Record<string, unknown> = {}
  for (const name of ['api', 'badge', 'date', 'format', 'record', 'reminder', 'theme', 'tips', 'ui', 'upload']) {
    modules[`../../utils/${name}`] = {}
  }
  modules['../../utils/format'] = { typeIcon: (type: string) => type }
  const definition = loadPage<HomeData, HomeCustom>('home', modules, {
    wx: { navigateTo: (options: WechatMiniprogram.NavigateToOption) => urls.push(options.url) },
  })
  const page = { ...definition, data: JSON.parse(JSON.stringify(definition.data)) as HomeData } as HomePage
  return { page, urls }
}

// 使用 WXML 中真实的 catchtap 和 data-field，避免只测方法却漏掉模板绑定。
function tapHomeStat(page: HomePage, className: string) {
  const tag = homeWxml.match(new RegExp(`<view\\b[^>]*class="[^"]*\\b${className}\\b[^"]*"[^>]*>`))?.[0]
  assert.ok(tag, `找不到 ${className}`)
  const handlerName = tag.match(/\bcatchtap="([^"]+)"/)?.[1]
  assert.ok(handlerName, '统计块应阻止点击冒泡到猫咪档案')
  const handler: unknown = page[handlerName]
  assert.equal(typeof handler, 'function', `缺少点击方法 ${handlerName}`)
  const field = tag.match(/\bdata-field="([^"]+)"/)?.[1]
  if (typeof handler === 'function') handler.call(page, { currentTarget: { dataset: { field } } })
}

function createEditor(getPet: (id: number) => Promise<Pet> = async () => pet) {
  const scrolls: WechatMiniprogram.PageScrollToOption[] = []
  const updates: { id: number; input: PetInput }[] = []
  const errors: unknown[] = []
  const callbacks: (() => void)[] = []
  let creates = 0
  const definition = loadPage<EditData, EditCustom>('pet-edit', {
    '../../utils/api': {
      api: {
        getPet,
        updatePet: async (id: number, input: PetInput) => { updates.push({ id, input }) },
        createPet: async () => { creates++; return pet },
      },
    },
    '../../utils/date': { today: () => testDate },
    '../../utils/format': { GENDERS: [] },
    '../../utils/theme': { theme: { primary: '' } },
    '../../utils/ui': { showError: (err: unknown) => errors.push(err), showSuccess: () => undefined, goBack: () => undefined },
    '../../utils/upload': {
      canUploadImages: () => false,
      displayImage: async (src: string) => src,
      isUploaded: (src: string) => src.startsWith('cloud://'),
    },
  }, {
    wx: {
      setNavigationBarTitle: () => undefined,
      showToast: () => undefined,
      pageScrollTo: (options: WechatMiniprogram.PageScrollToOption) => scrolls.push(options),
    },
    setTimeout: () => undefined, // 保存后的返回计时不属于此次测试，不创建真实定时器。
  })
  const data = JSON.parse(JSON.stringify(definition.data)) as EditData
  const page = {
    ...definition,
    data,
    setData(patch: Partial<EditData>, callback?: () => void) {
      // 微信允许 'form.birthday' 这样的路径；模拟它，才能测试真实输入事件和保存。
      for (const [key, value] of Object.entries(patch)) {
        const parts = key.split('.')
        let target = data as unknown as Record<string, unknown>
        for (const part of parts.slice(0, -1)) target = target[part] as Record<string, unknown>
        target[parts[parts.length - 1]] = value
      }
      if (callback) callbacks.push(callback)
    },
  } as EditPage
  return {
    page, scrolls, updates, errors,
    creates: () => creates,
    render: () => { callbacks.splice(0).forEach((callback) => callback()) },
  }
}

function plain(value: unknown): unknown {
  // VM 脚本的对象原型与 Node 不同；这里比较 JSON 数据，而不是执行环境的原型。
  return JSON.parse(JSON.stringify(value))
}

describe('首页主卡快捷编辑入口', () => {
  for (const [className, path] of [
    ['page-home__weight-stat', '/pages/record-edit/index?petId=ID&type=weight'],
    ['page-home__age-stat', '/pages/pet-edit/index?id=ID&field=birthday'],
    ['page-home__neutered-stat', '/pages/pet-edit/index?id=ID&field=neutered'],
  ]) {
    it(`${className} 从真实模板进入正确编辑页，并使用当前猫咪 ID`, () => {
      const { page, urls } = createHome()
      for (const id of [42, 77]) {
        page.data.current = {
          id, name: '福仔', avatar: '', titleColor: '', subtitle: '',
          weightText: '未称重', ageText: '未填写', neuteredText: '未绝育',
        }
        tapHomeStat(page, className)
        assert.equal(urls[urls.length - 1], path.replace('ID', String(id)))
      }
      assert.equal(urls.length, 2, '每次点击只导航一次')
    })
  }

  it('没有当前猫咪时不跳转，主卡其他区域仍打开档案', () => {
    const { page, urls } = createHome()
    for (const name of ['weight', 'age', 'neutered']) tapHomeStat(page, `page-home__${name}-stat`)
    assert.deepEqual(urls, [])
    page.data.current = { id: 42 } as HomeData['current']
    page.__onOpenPet()
    assert.deepEqual(urls, ['/pages/pet-detail/index?id=42'])
  })
})

describe('资料编辑页字段定位', () => {
  for (const field of ['birthday', 'neutered']) {
    it(`${field} 等待页面就绪和表单渲染后定位，不改变原资料`, async () => {
      const { page, scrolls, render } = createEditor()
      page.onReady?.() // 页面先就绪，资料稍后才返回。
      await page.onLoad?.({ id: '42', field })
      assert.deepEqual(scrolls, [], 'setData 的数据更新不等于视图已渲染')
      render()
      assert.deepEqual(plain(scrolls), [{ selector: `#pet-field-${field}`, duration: 200 }])
      // 导航和滚动方法正确还不够，模板里也必须存在对应节点和高亮条件。
      const tag = editWxml.match(new RegExp(`<view\\b[^>]*id="pet-field-${field}"[^>]*>`))?.[0]
      assert.ok(tag, '编辑页应有可定位的字段节点')
      assert.ok(tag.includes(`focusField === '${field}'`))
      assert.ok(tag.includes('page-pet-edit__field--focused'))
      assert.equal(page.data.petId, 42)
      assert.deepEqual(plain(page.data.form), {
        name: pet.name, breed: pet.breed, gender: pet.gender,
        birthday: pet.birthday, neutered: pet.neutered, note: pet.note,
      })
      assert.equal(page.data.avatarFile, pet.avatar_file_id)
    })
  }

  it('资料先返回时，仍等待页面 onReady 再定位', async () => {
    const { page, scrolls, render } = createEditor()
    await page.onLoad?.({ id: '42', field: 'birthday' })
    render()
    assert.deepEqual(scrolls, [])
    page.onReady?.()
    assert.deepEqual(plain(scrolls), [{ selector: '#pet-field-birthday', duration: 200 }])
  })

  it('普通编辑、非法字段和新建入口都不额外滚动', async () => {
    for (const query of [{ id: '42' }, { id: '42', field: 'name' }, { field: 'birthday' }]) {
      const { page, scrolls, render } = createEditor()
      await page.onLoad?.(query)
      render()
      page.onReady?.()
      assert.equal(page.data.focusField, '')
      assert.deepEqual(scrolls, [])
    }
  })

  it('资料加载期间不能保存，返回后迟到的响应也不会滚动其他页面', async () => {
    let finish: (value: Pet) => void = () => undefined
    const pending = new Promise<Pet>((resolvePet) => { finish = resolvePet })
    const { page, updates, creates, scrolls, render } = createEditor(() => pending)
    const loading = page.onLoad?.({ id: '42', field: 'birthday' })
    page.onReady?.()
    assert.equal(page.data.loading, true)
    assert.equal(page.data.petId, 42, '请求返回前也应明确这是编辑而不是新建')
    page.data.form.name = '提前填写'
    await page.__onSave()
    assert.deepEqual(updates, [])
    assert.equal(creates(), 0)
    page.onUnload?.()
    finish(pet)
    await loading
    render()
    assert.deepEqual(scrolls, [])
  })

  it('资料加载失败时保留错误状态，不能用空表单覆盖资料', async () => {
    const failure = new Error('测试加载失败')
    const { page, updates, creates, errors, scrolls, render } = createEditor(async () => { throw failure })
    await page.onLoad?.({ id: '42', field: 'neutered' })
    render()
    page.onReady?.()
    assert.equal(page.data.loading, false)
    assert.equal(page.data.loadFailed, true)
    page.data.form.name = '不能保存'
    await page.__onSave()
    assert.deepEqual(errors, [failure])
    assert.deepEqual(updates, [])
    assert.equal(creates(), 0)
    assert.deepEqual(scrolls, [])
  })

  it('改绝育并保存时保留其他字段和头像，未知生日仍然是 null', async () => {
    const { page, updates, creates, render } = createEditor(async () => ({ ...pet, birthday: null }))
    await page.onLoad?.({ id: '42', field: 'neutered' })
    render()
    assert.equal(page.data.form.birthday, '')
    page.__onNeuteredChange({ detail: { value: true } } as WechatMiniprogram.SwitchChange)
    await page.__onSave()
    assert.equal(creates(), 0)
    assert.deepEqual(plain(updates), [{
      id: 42,
      input: {
        name: pet.name, avatar_file_id: pet.avatar_file_id, breed: pet.breed,
        gender: pet.gender, birthday: null, neutered: true, note: pet.note,
      },
    }])
  })

  it('改生日并保存时保留绝育状态及其他资料', async () => {
    const { page, updates, render } = createEditor()
    await page.onLoad?.({ id: '42', field: 'birthday' })
    render()
    page.__onBirthdayChange({ detail: { value: '2024-08-12' } } as WechatMiniprogram.PickerChange)
    await page.__onSave()
    assert.deepEqual(plain(updates), [{
      id: 42,
      input: {
        name: pet.name, avatar_file_id: pet.avatar_file_id, breed: pet.breed,
        gender: pet.gender, birthday: '2024-08-12', neutered: pet.neutered, note: pet.note,
      },
    }])
  })
})
