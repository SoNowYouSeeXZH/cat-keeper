import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'

interface AvatarData {
  src: string
  petId: number
  images: { id: number; src: string }[]
  loaded: boolean
  loading: boolean
}

interface ImageEvent {
  currentTarget: { dataset: { attempt: number } }
}

interface Avatar {
  data: AvatarData
  setData(patch: Partial<AvatarData>): void
  __onLoad(event: ImageEvent): void
  __onError(event: ImageEvent): void
}

interface Definition {
  options: { virtualHost: boolean }
  data: Omit<AvatarData, 'src' | 'petId'>
  methods: Record<string, (this: Avatar, ...args: never[]) => void>
  observers: { 'src, petId'(this: Avatar): void }
  lifetimes: {
    created(this: Avatar): void
    attached(this: Avatar): void
    detached(this: Avatar): void
  }
}

const componentDir = resolve(__dirname, '../../src/components/pet-avatar')
const event = (attempt: number): ImageEvent => ({ currentTarget: { dataset: { attempt } } })

// 模拟图片事件和定时器，不联网，也不用实际等待 10 秒。
function createAvatar(src = 'cloud://test.private-file', petId = 42) {
  let definition!: Definition
  let nextTimer = 0
  const timers = new Map<number, { ms: number; callback: () => void }>()
  const warnings: unknown[] = []
  const source = readFileSync(resolve(componentDir, 'index.ts'), 'utf8')
  runInNewContext(transpileModule(source, {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText, {
    exports: {},
    Component(options: Definition) { definition = options },
    console: { warn: (...args: unknown[]) => warnings.push(args) },
    setTimeout(callback: () => void, ms: number) {
      const id = ++nextTimer
      timers.set(id, { ms, callback })
      return id
    },
    clearTimeout(id: number) { timers.delete(id) },
  })
  const data: AvatarData = Object.assign({}, definition.data, { src, petId, images: [] })
  const avatar = Object.assign({}, definition.methods, {
    data,
    setData(patch: Partial<AvatarData>) { Object.assign(data, patch) },
  }) as unknown as Avatar
  definition.lifetimes.created.call(avatar)
  definition.lifetimes.attached.call(avatar)
  return {
    avatar, timers, warnings, definition,
    change(nextSrc: string, nextPetId = petId) {
      Object.assign(data, { src: nextSrc, petId: nextPetId })
      definition.observers['src, petId'].call(avatar)
    },
    detach() { definition.lifetimes.detached.call(avatar) },
    fire(ms: number) {
      const entry = Array.from(timers.entries()).find(([, timer]) => timer.ms === ms)
      assert.ok(entry, `缺少 ${ms}ms 定时器`)
      timers.delete(entry[0])
      entry[1].callback()
    },
  }
}

describe('首页主卡头像加载恢复', () => {
  it('无照片时使用默认图，不发起加载或重试', () => {
    const { avatar, timers } = createAvatar('')
    assert.equal(avatar.data.images.length, 0)
    assert.equal(avatar.data.loaded, false)
    assert.equal(avatar.data.loading, false)
    assert.equal(timers.size, 0)
  })

  it('真实 load 前保留默认图，成功后才展示照片并撤销超时', () => {
    const { avatar, timers } = createAvatar()
    assert.equal(avatar.data.loading, true)
    assert.equal(avatar.data.loaded, false)
    const attempt = avatar.data.images[0].id
    avatar.__onLoad(event(attempt))
    assert.equal(avatar.data.loaded, true)
    assert.equal(avatar.data.loading, false)
    assert.equal(timers.size, 0)
  })

  it('失败后移除旧节点，再用新 key 重试同一 fileID，成功后恢复照片', () => {
    const test = createAvatar()
    const first = test.avatar.data.images[0]
    test.avatar.__onError(event(first.id))
    assert.equal(test.avatar.data.images.length, 0)
    assert.equal(test.avatar.data.loaded, false)
    test.fire(400)
    const second = test.avatar.data.images[0]
    assert.ok(second.id > first.id, '不同 key 才能重新创建 image')
    assert.equal(second.src, first.src, '不要给 cloud fileID 拼无效的缓存查询参数')
    test.avatar.__onLoad(event(second.id))
    assert.equal(test.avatar.data.loaded, true)
    assert.equal(test.timers.size, 0)
    assert.equal(JSON.stringify(test.warnings).includes('private-file'), false)
  })

  it('最多重试一次，第二次失败保留默认图且不留下定时器', () => {
    const test = createAvatar()
    test.avatar.__onError(event(test.avatar.data.images[0].id))
    test.fire(400)
    test.avatar.__onError(event(test.avatar.data.images[0].id))
    assert.equal(test.avatar.data.loaded, false)
    assert.equal(test.avatar.data.images.length, 0)
    assert.equal(test.avatar.data.loading, false)
    assert.equal(test.timers.size, 0)
    assert.equal(test.warnings.length, 2)
  })

  it('图片一直不回调也有等待出口，不会一直显示加载占位', () => {
    const test = createAvatar()
    test.fire(10000)
    test.fire(400)
    test.fire(10000)
    assert.equal(test.avatar.data.loading, false)
    assert.equal(test.avatar.data.loaded, false)
    assert.equal(test.timers.size, 0)
  })

  it('旧节点重复报错和迟到 load 不会终止或覆盖新重试', () => {
    const test = createAvatar()
    const first = test.avatar.data.images[0].id
    test.avatar.__onError(event(first))
    test.avatar.__onError(event(first))
    test.avatar.__onLoad(event(first))
    assert.equal(test.warnings.length, 1)
    assert.equal(test.avatar.data.loaded, false)
    test.fire(400)
    const second = test.avatar.data.images[0].id
    test.avatar.__onError(event(first))
    test.avatar.__onLoad(event(first))
    assert.equal(test.avatar.data.loaded, false)
    assert.equal(test.timers.size, 1)
    test.avatar.__onLoad(event(second))
    test.avatar.__onError(event(second))
    assert.equal(test.avatar.data.loaded, true)
    assert.equal(test.timers.size, 0)
  })

  it('切猫或换头像作废旧事件、旧重试，同一 URL 的新猫也重新加载', () => {
    const test = createAvatar()
    const first = test.avatar.data.images[0].id
    test.avatar.__onError(event(first))
    test.change('cloud://new-avatar', 43)
    const second = test.avatar.data.images[0].id
    test.avatar.__onLoad(event(first))
    test.avatar.__onError(event(first))
    assert.equal(test.avatar.data.images[0].src, 'cloud://new-avatar')
    assert.equal(test.avatar.data.loaded, false)
    assert.equal(Array.from(test.timers.values()).some((timer) => timer.ms === 400), false)
    test.avatar.__onLoad(event(second))
    test.change('cloud://new-avatar', 44)
    assert.equal(test.avatar.data.loaded, false)
    assert.ok(test.avatar.data.images[0].id > second)
    test.change('', 44)
    assert.equal(test.avatar.data.images.length, 0)
    assert.equal(test.timers.size, 0)
  })

  it('后台刷新相同猫和头像不重建节点，避免图片闪烁', () => {
    const test = createAvatar()
    const first = test.avatar.data.images[0].id
    test.avatar.__onLoad(event(first))
    test.change(test.avatar.data.src, test.avatar.data.petId)
    assert.equal(test.avatar.data.loaded, true)
    assert.equal(test.avatar.data.images[0].id, first)
    assert.equal(test.timers.size, 0)
  })

  it('组件销毁时取消重试，迟到事件不更新视图', () => {
    const test = createAvatar()
    const first = test.avatar.data.images[0].id
    test.avatar.__onError(event(first))
    test.detach()
    const snapshot = JSON.stringify(test.avatar.data)
    test.avatar.__onLoad(event(first))
    test.avatar.__onError(event(first))
    assert.equal(test.timers.size, 0)
    assert.equal(JSON.stringify(test.avatar.data), snapshot)
  })

  it('首页主卡使用组件，保留点击档案入口和原有头像尺寸', () => {
    const pagesDir = resolve(__dirname, '../../src/pages/home')
    const home = readFileSync(resolve(pagesDir, 'index.wxml'), 'utf8')
    const json = JSON.parse(readFileSync(resolve(pagesDir, 'index.json'), 'utf8')) as {
      usingComponents: Record<string, string>
    }
    const template = readFileSync(resolve(componentDir, 'index.wxml'), 'utf8')
    assert.equal(json.usingComponents['pet-avatar'], '/components/pet-avatar/index')
    assert.ok(home.includes('<pet-avatar src="{{current.avatar}}" pet-id="{{current.id}}" />'))
    assert.match(home, /class="card" bindtap="__onOpenPet"/)
    assert.ok(home.includes('class="avatar avatar--md"'))
    assert.ok(template.includes('wx:if="{{!loaded}}"'))
    assert.ok(template.includes('wx:key="id"'))
    assert.ok(template.includes('bindload="__onLoad"'))
    assert.ok(template.includes('binderror="__onError"'))
    assert.equal(createAvatar().definition.options.virtualHost, true)
  })
})
