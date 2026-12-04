import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'
import { config } from '../src/config'
import { isCancel } from '../src/utils/ui'

interface GameData {
  name: string
  entryText: string
  opening: boolean
}

interface GameComponent {
  data: GameData
  __disposed: boolean
  setData(patch: Partial<GameData>): void
  __onOpen(): Promise<void>
}

interface GameDefinition {
  data: GameData
  methods: { __onOpen(this: GameComponent): Promise<void> }
  lifetimes: {
    created(this: GameComponent): void
    detached(this: GameComponent): void
  }
}

interface NavigateOptions {
  appId: string
  envVersion: string
  path?: string
  extraData?: unknown
}

const srcDir = resolve(__dirname, '../../src')
const componentDir = resolve(srcDir, 'components/game-entry')
const wxml = readFileSync(resolve(componentDir, 'index.wxml'), 'utf8')

// 执行真实组件与取消判断，微信跳转替换为本地 Promise，不实际打开或上传小游戏。
function createEntry(navigate: () => Promise<unknown> = async () => ({})) {
  let definition!: GameDefinition
  const calls: NavigateOptions[] = []
  const toasts: unknown[] = []
  const warnings: unknown[] = []
  const source = readFileSync(resolve(componentDir, 'index.ts'), 'utf8')
  runInNewContext(transpileModule(source, {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText, {
    exports: {},
    console: { warn: (...args: unknown[]) => warnings.push(args) },
    Component(options: GameDefinition) { definition = options },
    require(id: string): unknown {
      if (id === '../../config') return { config }
      if (id === '../../utils/ui') return { isCancel }
      throw new Error(`游戏入口不应依赖其他模块：${id}`)
    },
    wx: {
      navigateToMiniProgram(options: NavigateOptions) {
        calls.push(options)
        return navigate()
      },
      showToast(options: unknown) { toasts.push(options) },
    },
  })
  assert.ok(definition?.data)
  const data = { ...definition.data }
  const component: GameComponent = {
    data,
    __disposed: false,
    __onOpen: definition.methods.__onOpen,
    setData(patch) { Object.assign(data, patch) },
  }
  definition.lifetimes.created.call(component)
  return {
    component, calls, toasts, warnings,
    detach() { definition.lifetimes.detached.call(component) },
  }
}

function deferred() {
  let resolveTask!: (value: unknown) => void
  let rejectTask!: (err: unknown) => void
  const promise = new Promise<unknown>((resolveValue, rejectValue) => {
    resolveTask = resolveValue
    rejectTask = rejectValue
  })
  return { promise, resolve: resolveTask, reject: rejectTask }
}

describe('罗小小拼拼豆入口', () => {
  it('使用目标 AppID 打开正式版，不携带页面路径或业务数据', async () => {
    const { component, calls, toasts } = createEntry()
    assert.equal(component.data.name, '罗小小拼拼豆')
    assert.equal(component.data.entryText, '猫咪休息了吗，我们也玩一会儿？')
    const handler = wxml.match(/bindtap="([^"]+)"/)?.[1]
    assert.equal(handler, '__onOpen')
    await component.__onOpen()
    assert.equal(calls.length, 1)
    assert.equal(calls[0].appId, 'wxe27b68162a39cd9a')
    assert.equal(calls[0].envVersion, 'release')
    assert.equal(calls[0].path, undefined)
    assert.equal(calls[0].extraData, undefined)
    assert.equal(component.data.opening, false)
    assert.deepEqual(toasts, [])
  })

  it('跳转确认未结束时连续点击只发送一次，结束后可以再次打开', async () => {
    const slow = deferred()
    const { component, calls } = createEntry(() => slow.promise)
    const first = component.__onOpen()
    assert.equal(calls.length, 1, '第一次点击同步调用 API，保留用户手势')
    assert.equal(component.data.opening, true)
    await component.__onOpen()
    assert.equal(calls.length, 1)
    slow.resolve({})
    await first
    await component.__onOpen()
    assert.equal(calls.length, 2)
  })

  it('用户取消微信跳转确认时不显示错误，并允许重试', async () => {
    const { component, toasts, warnings } = createEntry(async () => {
      throw { errMsg: 'navigateToMiniProgram:fail cancel' }
    })
    await component.__onOpen()
    assert.deepEqual(toasts, [])
    assert.deepEqual(warnings, [])
    assert.equal(component.data.opening, false)
  })

  it('真正失败或 API 同步抛错时给出提示，恢复后可以再次点击', async () => {
    for (const navigate of [
      async () => { throw { errMsg: 'navigateToMiniProgram:fail invalid appid' } },
      () => { throw new Error('接口不可用') },
    ]) {
      let failed = false
      const { component, calls, toasts } = createEntry(() => {
        if (failed) return Promise.resolve({})
        failed = true
        return navigate()
      })
      await component.__onOpen()
      assert.equal(toasts.length, 1)
      assert.equal(component.data.opening, false)
      await component.__onOpen()
      assert.equal(calls.length, 2)
      assert.equal(toasts.length, 1)
      assert.equal(component.data.opening, false)
    }
  })

  it('组件销毁后迟到的失败不提示、不改状态，也不能重新打开', async () => {
    const slow = deferred()
    const { component, calls, toasts, detach } = createEntry(() => slow.promise)
    const task = component.__onOpen()
    detach()
    const snapshot = JSON.stringify(component.data)
    slow.reject({ errMsg: 'navigateToMiniProgram:fail' })
    await task
    assert.equal(JSON.stringify(component.data), snapshot)
    assert.deepEqual(toasts, [])
    await component.__onOpen()
    assert.equal(calls.length, 1)
  })

  it('组件销毁后迟到的成功也不改视图状态', async () => {
    const slow = deferred()
    const { component, toasts, detach } = createEntry(() => slow.promise)
    const task = component.__onOpen()
    detach()
    const snapshot = JSON.stringify(component.data)
    slow.resolve({})
    await task
    assert.equal(JSON.stringify(component.data), snapshot)
    assert.deepEqual(toasts, [])
  })

  for (const page of ['home', 'mine']) {
    it(`${page} 注册共享入口，并放在登录加载条件外`, () => {
      const json = JSON.parse(readFileSync(resolve(srcDir, `pages/${page}/index.json`), 'utf8')) as {
        usingComponents: Record<string, string>
      }
      const template = readFileSync(resolve(srcDir, `pages/${page}/index.wxml`), 'utf8')
      assert.equal(json.usingComponents['game-entry'], '/components/game-entry/index')
      assert.equal((template.match(/<game-entry\b/g) || []).length, 1)
      // 所有业务 block 都在入口前闭合；无猫、首次加载和失败都不会隐藏它。
      const entryPosition = template.indexOf('<game-entry')
      assert.ok(template.lastIndexOf('</block>') < entryPosition)
      assert.ok(entryPosition < template.indexOf('<profile-sheet'))
    })
  }
})
