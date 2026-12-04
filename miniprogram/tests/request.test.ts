import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'

type RequestModule = typeof import('../src/utils/request')

interface CloudResponse {
  statusCode: number
  data: unknown
  callID: string
}

interface CloudOptions {
  path: string
  method: string
  timeout: number
  data?: unknown
}

function deferred<T>() {
  let resolveTask!: (value: T) => void
  let rejectTask!: (reason: unknown) => void
  const promise = new Promise<T>((resolveValue, rejectValue) => {
    resolveTask = resolveValue
    rejectTask = rejectValue
  })
  return { promise, resolve: resolveTask, reject: rejectTask }
}

const me = { user_id: 1, household_id: 1, role: 'owner', display_name: '' }
const response = (data: unknown = me, statusCode = 200): CloudResponse => ({ statusCode, data, callID: 'test-call-id' })

// 执行真实请求层，云调用和时钟全部替换；慢响应测试不等待真实的 30 秒，也不会访问云端。
function createClient(
  call: (options: CloudOptions) => Promise<CloudResponse>,
  developmentLogin = false,
) {
  const source = readFileSync(resolve(__dirname, '../../src/utils/request.ts'), 'utf8')
  const compiled = transpileModule(source, {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText
  const exports: Partial<RequestModule> = {}
  const calls: CloudOptions[] = []
  const warnings: unknown[][] = []
  let now = 0
  let nextTimer = 0
  const timers = new Map<number, { ms: number; callback: () => void }>()
  runInNewContext(compiled, {
    exports,
    Date: { now: () => now },
    console: { warn: (...args: unknown[]) => warnings.push(args) },
    setTimeout(callback: () => void, ms: number) {
      const id = ++nextTimer
      timers.set(id, { ms, callback })
      return id
    },
    clearTimeout(id: number) { timers.delete(id) },
    require(id: string): unknown {
      if (id === '../config') {
        return { config: { devMode: developmentLogin, devWxLogin: developmentLogin, envId: 'test-env', serviceName: 'test-service' } }
      }
      throw new Error(`测试不支持的依赖：${id}`)
    },
    wx: {
      cloud: {
        callContainer(options: CloudOptions) {
          calls.push(options)
          return call(options)
        },
      },
      login: async () => ({ code: 'one-use-code' }),
      request(options: CloudOptions & { fail: (err: { errMsg: string }) => void }) {
        calls.push(options)
        options.fail({ errMsg: 'request:fail timeout' })
      },
    },
  })
  return {
    client: exports as RequestModule,
    calls,
    warnings,
    timers,
    fire(ms: number) {
      const entry = Array.from(timers.entries()).find(([, timer]) => timer.ms === ms)
      assert.ok(entry, `缺少 ${ms}ms 定时器`)
      timers.delete(entry[0])
      now += ms
      entry[1].callback()
    },
  }
}

async function flush() {
  // Promise 链跨 VM 与测试环境，连续让出微任务队列即可，不创建真实等待计时。
  for (let i = 0; i < 15; i++) await Promise.resolve()
}

function errorCode(expected: string) {
  return (err: unknown): boolean =>
    typeof err === 'object' && err !== null && (err as { code?: unknown }).code === expected
}

describe('云托管冷启动和请求恢复', () => {
  it('首次会话留出 30 秒等待，多页面共用一次初始化', async () => {
    const slow = deferred<CloudResponse>()
    const { client, calls, timers } = createClient(() => slow.promise)
    const first = client.ensureSession()
    const second = client.ensureSession()
    const force = client.ensureSession(true)
    assert.equal(first, second)
    assert.equal(first, force)
    assert.equal(calls.length, 1)
    assert.equal(calls[0].timeout, 30000)
    assert.equal(timers.size, 1)
    slow.resolve(response())
    assert.equal((await first).user_id, 1)
    assert.equal(timers.size, 0, '成功后应撤销超时定时器')
  })

  it('会话网络失败后延迟重试一次，成功后继续发业务请求', async () => {
    let sessions = 0
    const test = createClient(async (options) => {
      if (options.path.endsWith('/session') && ++sessions === 1) throw { errCode: -1, errMsg: 'gateway unavailable' }
      return response(options.path.endsWith('/pets') ? { items: [] } : me)
    })
    const pets = test.client.request<{ items: unknown[] }>('GET', '/pets')
    const user = test.client.request<typeof me>('GET', '/me')
    await flush()
    assert.equal(test.calls.length, 1, '重试间隔内不能抢跑业务请求')
    test.fire(1500)
    assert.equal((await pets).items.length, 0)
    assert.equal((await user).user_id, 1)
    assert.equal(sessions, 2)
    assert.equal(test.calls.find((item) => item.path.endsWith('/pets'))?.timeout, 20000)
  })

  it('SDK 不回调时也能超时退出，迟到响应不覆盖新会话', async () => {
    const firstCall = deferred<CloudResponse>()
    let count = 0
    const test = createClient(async () => ++count === 1 ? firstCall.promise : response())
    const task = test.client.ensureSession()
    test.fire(30000)
    await flush()
    test.fire(1500)
    await task
    firstCall.resolve(response({ ...me, user_id: 999 }))
    await flush()
    assert.equal((await test.client.ensureSession()).user_id, 1)
    assert.equal(test.timers.size, 0)
    assert.equal(test.warnings.length, 1)
  })

  it('两次失败后会话缓存清除，点击重试可以重新连接', async () => {
    let count = 0
    const test = createClient(async () => {
      if (++count <= 2) throw { errMsg: 'temporary failure' }
      return response()
    })
    const rejected = assert.rejects(test.client.ensureSession(), errorCode('NETWORK'))
    await flush()
    test.fire(1500)
    await rejected
    assert.equal(test.calls.length, 2)
    assert.equal((await test.client.ensureSession()).user_id, 1)
    assert.equal(test.calls.length, 3)
  })

  it('两次无响应超时后停止重试，不留下计时器', async () => {
    const test = createClient(() => new Promise<CloudResponse>(() => undefined))
    const rejected = assert.rejects(test.client.ensureSession(), errorCode('TIMEOUT'))
    test.fire(30000)
    await flush()
    test.fire(1500)
    await flush()
    test.fire(30000)
    await rejected
    assert.equal(test.calls.length, 2)
    assert.equal(test.timers.size, 0)
  })

  it('会话收到 503 时可恢复，401 则不延迟重试', async () => {
    let count = 0
    const test = createClient(async () => ++count === 1 ? response({}, 503) : response())
    const session = test.client.ensureSession()
    await flush()
    test.fire(1500)
    await session
    assert.equal(test.calls.length, 2)

    const denied = createClient(async () => response({ code: 'NO_IDENTITY', message: '缺少身份' }, 401))
    await assert.rejects(denied.client.ensureSession(), errorCode('NO_IDENTITY'))
    assert.equal(denied.calls.length, 1)
    assert.equal(denied.timers.size, 0)
  })

  it('GET 收到临时网关错误只重试一次，业务 500 不重试', async () => {
    const test = createClient(async (options) => response(options.path.endsWith('/session') ? me : {}, options.path.endsWith('/session') ? 200 : 504))
    const rejected = assert.rejects(test.client.request('GET', '/pets'), errorCode('HTTP_504'))
    await flush()
    test.fire(1500)
    await rejected
    assert.equal(test.calls.filter((call) => call.path.endsWith('/pets')).length, 2)

    const broken = createClient(async (options) => response({}, options.path.endsWith('/session') ? 200 : 500))
    await assert.rejects(broken.client.request('GET', '/pets'), errorCode('HTTP_500'))
    assert.equal(broken.calls.length, 2)
    assert.equal(broken.timers.size, 0)
  })

  it('GET 网络失败先延迟再重试，恢复后不留下计时器', async () => {
    let reads = 0
    const test = createClient(async (options) => {
      if (options.path.endsWith('/session')) return response()
      if (++reads === 1) throw { errMsg: 'connection interrupted' }
      return response({ items: [] })
    })
    const result = test.client.request<{ items: unknown[] }>('GET', '/pets')
    await flush()
    assert.equal(reads, 1)
    test.fire(1500)
    assert.equal((await result).items.length, 0)
    assert.equal(reads, 2)
    assert.equal(test.timers.size, 0)
  })

  for (const method of ['POST', 'PUT', 'DELETE'] as const) {
    it(`${method} 业务网络失败不自动重发，避免重复修改`, async () => {
      const test = createClient(async (options) => {
        if (options.path.endsWith('/session')) return response()
        throw { errMsg: 'network disconnected' }
      })
      await assert.rejects(test.client.request(method, '/pets', { name: '福仔' }), errorCode('NETWORK'))
      assert.equal(test.calls.filter((call) => !call.path.endsWith('/session')).length, 1)
      assert.equal(test.timers.size, 0)
    })
  }

  it('登录 code 是一次性的，开发模式 /login 失败不能自动复用 code', async () => {
    const test = createClient(async () => response(), true)
    await assert.rejects(test.client.ensureSession(), errorCode('TIMEOUT'))
    assert.equal(test.calls.length, 1)
    assert.equal(test.calls[0].method, 'POST')
    assert.deepEqual(JSON.parse(JSON.stringify(test.calls[0].data)), { code: 'one-use-code' })
    assert.equal(test.timers.size, 0)
  })

  it('并发 401 共用会话恢复，迟到的旧 401 不会再登录一次', async () => {
    const staleMe = deferred<CloudResponse>()
    const stalePets = deferred<CloudResponse>()
    const refresh = deferred<CloudResponse>()
    let sessionCount = 0
    let meCount = 0
    let petsCount = 0
    const test = createClient((options) => {
      if (options.path.endsWith('/session')) return ++sessionCount === 1 ? Promise.resolve(response()) : refresh.promise
      if (options.path.endsWith('/me') && ++meCount === 1) return staleMe.promise
      if (options.path.endsWith('/pets') && ++petsCount === 1) return stalePets.promise
      return Promise.resolve(response())
    })
    await test.client.ensureSession()
    const first = test.client.request('GET', '/me')
    const second = test.client.request('GET', '/pets')
    await flush()
    staleMe.resolve(response({}, 401))
    await flush()
    assert.equal(sessionCount, 2)
    refresh.resolve(response())
    await first
    stalePets.resolve(response({}, 401))
    await second
    assert.equal(sessionCount, 2, '恢复完成后晚到的旧请求错误应复用新会话')
    assert.equal(test.timers.size, 0)
  })

  it('延迟重试使用新会话后收到 401，必须恢复该次实际发送的会话', async () => {
    let sessions = 0
    let reads = 0
    const test = createClient(async (options) => {
      if (options.path.endsWith('/session')) { sessions++; return response() }
      if (++reads === 1) throw { errMsg: 'connection lost' }
      if (reads === 2) return response({ code: 'NOT_REGISTERED', message: '没有家庭' }, 401)
      return response()
    })
    await test.client.ensureSession()
    const result = test.client.request('GET', '/me')
    await flush()
    await test.client.ensureSession(true)
    assert.equal(sessions, 2, '另一请求已建立新会话')
    test.fire(1500)
    await result
    assert.equal(sessions, 3, '重试使用新会话后身份失效，仍需再次恢复')
    assert.equal(reads, 3)
  })

  it('401 恢复前后共用一次网络重试额度', async () => {
    let reads = 0
    const statuses = [503, 401, 503, 200]
    const test = createClient(async (options) => {
      if (options.path.endsWith('/session')) return response()
      return response({}, statuses[reads++])
    })
    const rejected = assert.rejects(test.client.request('GET', '/me'), errorCode('HTTP_503'))
    await flush()
    test.fire(1500)
    await rejected
    assert.equal(reads, 3, '一次网络重试加一次身份恢复，不再获得第二次网络重试')
    assert.equal(test.timers.size, 0)
  })

  it('业务等待另一个会话恢复失败时直接退出，不自动追加一轮登录', async () => {
    let sessions = 0
    const test = createClient((options) => {
      if (options.path.endsWith('/session')) {
        sessions++
        return sessions === 1 ? Promise.resolve(response()) : new Promise<CloudResponse>(() => undefined)
      }
      throw new Error('会话恢复失败后不应该发送业务请求')
    })
    await test.client.ensureSession()
    const read = assert.rejects(test.client.request('GET', '/pets'), errorCode('TIMEOUT'))
    const forced = assert.rejects(test.client.ensureSession(true), errorCode('TIMEOUT'))
    await flush()
    test.fire(30000)
    await flush()
    test.fire(1500)
    await flush()
    test.fire(30000)
    await Promise.all([read, forced])
    assert.equal(sessions, 3, '只有初始一次和恢复两次，没有额外一轮登录')
    assert.equal(test.calls.filter((item) => !item.path.endsWith('/session')).length, 0)
    assert.equal(test.timers.size, 0)
  })

  it('诊断保留错误码、调用信息和耗时，不输出邀请凭据或请求体', async () => {
    const secret = 'private-invite'
    const test = createClient(async (options) => {
      if (options.path.endsWith('/session')) return response()
      throw { errCode: -502, errMsg: `fail https://example.com?token=${secret} openid=private-user "token":"json-secret" Authorization: Bearer private-bearer {"data":{"note":"private-body"}}` }
    })
    const rejected = assert.rejects(test.client.request('GET', `/household/invites/${secret}?token=${secret}`), (err: unknown) => {
      if (!(err instanceof test.client.ApiError)) return false
      assert.equal(err.diagnostic?.errCode, -502)
      assert.equal(err.diagnostic?.path, '/api/v1/household/invites/[已隐藏]')
      return true
    })
    await flush()
    test.fire(1500)
    await rejected
    const logs = JSON.stringify(test.warnings)
    assert.equal(logs.includes(secret), false)
    assert.equal(logs.includes('private-user'), false)
    assert.equal(logs.includes('json-secret'), false)
    assert.equal(logs.includes('private-bearer'), false)
    assert.equal(logs.includes('private-body'), false)
    assert.equal(test.timers.size, 0)
  })
})
