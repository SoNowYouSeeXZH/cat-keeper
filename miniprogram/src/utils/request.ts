import { config } from '../config'
import { ApiErrorBody, LoginResult, Me } from '../types/api'

/** 小程序的 wx.request 和 callContainer 都不支持 PATCH，所以只有这四种 */
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE'

/** 只记录诊断所需字段，不记录请求体、身份头或完整响应，避免把用户资料写进日志。 */
interface RequestDiagnostic {
  method: HttpMethod
  path: string
  durationMs: number
  errCode?: string | number
  errMsg?: string
  callID?: string
}

/** 接口错误。message 展示给用户，diagnostic 留给真机调试定位云调用失败。 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly diagnostic?: RequestDiagnostic

  constructor(status: number, code: string, message: string, diagnostic?: RequestDiagnostic) {
    super(message)
    this.status = status
    this.code = code
    this.diagnostic = diagnostic
  }
}

interface RawResponse {
  statusCode: number
  data: unknown
  diagnostic?: RequestDiagnostic
}

const NETWORK_MESSAGE = '暂时连接不上服务，请稍后重试'
const TIMEOUT_MESSAGE = '连接超时，请稍后重试'
const REQUEST_TIMEOUT_MS = 20000
// 首次登录可能要等待容器和数据库唤醒，比普通业务请求多留一些时间。
const SESSION_TIMEOUT_MS = 30000
const RETRY_DELAY_MS = 1500

/** SDK 文案可能夹带正文或凭据，只提取已知错误类别，不把任意原文写入日志。 */
function diagnosticError(err: unknown): Pick<RequestDiagnostic, 'errCode' | 'errMsg'> {
  if (typeof err !== 'object' || err === null) return {}
  const value = err as { errCode?: unknown; errMsg?: unknown; message?: unknown }
  const errCode = typeof value.errCode === 'number' ? value.errCode
    : typeof value.errCode === 'string' && /^-?\d{1,12}$/.test(value.errCode) ? value.errCode : undefined
  const text = typeof value.errMsg === 'string' ? value.errMsg : typeof value.message === 'string' ? value.message : ''
  let errMsg = 'cloud SDK call failed'
  if (/timeout|timed out/i.test(text)) errMsg = 'request timeout'
  else if (/network|connection|disconnected/i.test(text)) errMsg = 'network connection failed'
  else if (/gateway|unavailable/i.test(text)) errMsg = 'gateway unavailable'
  else if (/permission|denied|unauthorized/i.test(text)) errMsg = 'cloud permission denied'
  else if (/env|service.*not found/i.test(text)) errMsg = 'cloud environment or service unavailable'
  return { errCode, errMsg }
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

/** 开发模式下当前模拟的用户：「我的」页切换过就用切换后的，否则用配置里的默认值 */
export function devOpenId(): string {
  const saved: unknown = wx.getStorageSync('devOpenId')
  return typeof saved === 'string' && saved !== '' ? saved : config.devOpenId
}

/**
 * 真实登录时 /login 签发的 token。只放在内存里、不存本地缓存：
 * 小程序每次启动都会重新登录拿新的；token 过期了，请求收到 401 也会自动重新登录。
 */
let token = ''

/** 开发模式下表明身份的请求头：真实登录时带 token，模拟身份时带 X-Dev-OpenID */
function devHeader(): WechatMiniprogram.IAnyObject {
  if (!config.devWxLogin) return { 'X-Dev-OpenID': devOpenId() }
  // 还没登录时（正在调 /login）不带身份
  return token ? { Authorization: `Bearer ${token}` } : {}
}

/**
 * 发出一次请求，不做重试和自动登录。
 * 开发模式走 wx.request 到本机；正式环境走 callContainer：请求经微信专线到云托管，
 * 微信会在 header 里自动带上用户的 openid，前端不需要也拿不到 openid。
 */
function send(method: HttpMethod, path: string, data?: object): Promise<RawResponse> {
  const url = `/api/v1${path}`
  const startedAt = Date.now()
  const timeout = path === '/session' ? SESSION_TIMEOUT_MS : REQUEST_TIMEOUT_MS
  // 不记查询参数：例如邀请链接里的 token 不应出现在诊断日志中。
  const safePath = url.split('?')[0].replace(/(\/household\/invites\/)[^/]+/, '$1[已隐藏]')
  const diagnostic: RequestDiagnostic = { method, path: safePath, durationMs: 0 }
  const failure = (err: unknown, timedOut = false): ApiError => {
    const detail = Object.assign({}, diagnostic, diagnosticError(err), { durationMs: Date.now() - startedAt })
    console.warn('接口连接失败', detail)
    return new ApiError(0, timedOut ? 'TIMEOUT' : 'NETWORK', timedOut ? TIMEOUT_MESSAGE : NETWORK_MESSAGE, detail)
  }
  // object 转成微信 API 要求的类型；我们传的都是普通的 JSON 对象
  const body = data as WechatMiniprogram.IAnyObject | undefined

  if (config.devMode) {
    return new Promise<RawResponse>((resolve, reject) => {
      wx.request({
        url: config.devBaseUrl + url,
        method,
        data: body,
        header: devHeader(),
        timeout,
        success: (res) => resolve({ statusCode: res.statusCode, data: res.data }),
        fail: (err) => reject(failure(err, /timeout/i.test(err.errMsg))),
      })
    })
  }

  // SDK 的 timeout 和本地计时一起使用；即使 SDK 长时间不回调，也要退出加载态。
  // callContainer 没有暴露取消句柄，超时后的迟到响应只能忽略，不能再更新页面。
  return new Promise<RawResponse>((resolve, reject) => {
    let settled = false
    const timer = setTimeout(() => {
      if (settled) return
      settled = true
      reject(failure({ errMsg: 'callContainer timeout' }, true))
    }, timeout)
    const fail = (err: unknown) => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      const detail = diagnosticError(err)
      reject(failure(err, /timeout/i.test(detail.errMsg || '')))
    }
    try {
      wx.cloud.callContainer({
        config: { env: config.envId },
        path: url,
        method,
        data: body,
        header: { 'X-WX-SERVICE': config.serviceName },
        timeout,
      }).then((res) => {
        if (settled) return
        settled = true
        clearTimeout(timer)
        resolve({
          statusCode: res.statusCode,
          data: res.data as unknown,
          diagnostic: Object.assign({}, diagnostic, { durationMs: Date.now() - startedAt, callID: res.callID }),
        })
      }, fail)
    } catch (err) {
      fail(err)
    }
  })
}

/** 判断响应体是不是后端的错误格式。参数是 unknown，所以要逐个字段检查类型 */
function isErrorBody(x: unknown): x is ApiErrorBody {
  if (typeof x !== 'object' || x === null) return false
  const body = x as Partial<ApiErrorBody>
  return typeof body.code === 'string' && typeof body.message === 'string'
}

/** 2xx 返回数据，其他状态码抛出 ApiError */
function unwrap<T>(res: RawResponse): T {
  if (res.statusCode >= 200 && res.statusCode < 300) {
    return res.data as T
  }
  if (isErrorBody(res.data)) {
    if (res.diagnostic) console.warn('接口返回错误', Object.assign({}, res.diagnostic, { status: res.statusCode, code: res.data.code }))
    throw new ApiError(res.statusCode, res.data.code, res.data.message, res.diagnostic)
  }
  if (res.diagnostic) console.warn('接口返回错误', Object.assign({}, res.diagnostic, { status: res.statusCode }))
  throw new ApiError(res.statusCode, `HTTP_${res.statusCode}`, '服务器开小差了，请稍后再试', res.diagnostic)
}

/** 网关的暂时不可用可以重试；鉴权错误、参数错误和普通业务 500 不盲目重试。 */
function temporaryStatus(status: number): boolean {
  return status === 502 || status === 503 || status === 504
}

interface RetryBudget {
  remaining: number
  /** 对应最近一次实际发送，不是调用开始时的会话；延迟等待期间会话可能已经变化。 */
  sessionAtSend: Promise<Me> | null
}

/**
 * 读取和会话初始化最多延迟重试一次，给冷启动留出恢复时间。
 * /session 按 openid 找或建用户，后端用唯一索引防重复；其他写操作不能自动重发。
 */
async function sendWithRetry(
  method: HttpMethod,
  path: string,
  data?: object,
  budget: RetryBudget = { remaining: 1, sessionAtSend: null },
): Promise<RawResponse> {
  const safeToRetry = method === 'GET' || (method === 'POST' && path === '/session')
  while (true) {
    // 退避期间别的请求可能正在恢复身份，等它完成后再发业务请求。
    // 等会话失败要直接退出，不能被下面的业务重试再启动一整轮登录。
    if (path !== '/session' && path !== '/login') await ensureSession()
    budget.sessionAtSend = session
    try {
      const res = await send(method, path, data)
      if (!safeToRetry || budget.remaining === 0 || !temporaryStatus(res.statusCode)) return res
    } catch (err) {
      if (!safeToRetry || budget.remaining === 0 || !(err instanceof ApiError) || (err.code !== 'NETWORK' && err.code !== 'TIMEOUT')) throw err
    }
    // 额度减到 0 后，下次只会返回或抛错，因此循环最多执行两次。
    budget.remaining--
    await wait(RETRY_DELAY_MS)
  }
}

let session: Promise<Me> | null = null
let sessionPending = false

/**
 * 用 wx.login 拿到的一次性 code 换 token（开发模式下的真实登录）。
 * code 5 分钟内有效、只能用一次，所以每次登录都重新取。
 * /login 同时会找或建用户和家庭，作用和 POST /session 一样，登录后不用再调 /session。
 */
async function login(): Promise<Me> {
  // 重新登录时先清掉旧 token：/login 不需要身份，也不该带着已经过期的 token 发出去
  token = ''
  const { code } = await wx.login({ timeout: 10000 }).catch((): never => {
    throw new ApiError(0, 'LOGIN_FAILED', '微信登录失败，请稍后再试')
  })
  const result = unwrap<LoginResult>(await send('POST', '/login', { code }))
  token = result.token
  return result.me
}

/**
 * 确保已经登录：真实登录时调 /login，否则调 POST /session（找或建用户和家庭）。
 * 小程序启动时多个页面请求同时发出，这里共用同一个 Promise，登录只会做一次。
 */
export function ensureSession(force = false): Promise<Me> {
  // 多个 401 同时到达时，也复用正在建立的会话，而不是每个请求各登录一次。
  if (!session || (force && !sessionPending)) {
    const task = config.devMode && config.devWxLogin ? login() : sendWithRetry('POST', '/session').then((res) => unwrap<Me>(res))
    session = task
    sessionPending = true
    task.then(() => {
      if (session === task) sessionPending = false
    }, () => {
      // 登录失败时清掉缓存，页面上的重试按钮可以真正重新建立会话。
      if (session === task) {
        session = null
        sessionPending = false
      }
    })
  }
  return session
}

/** 业务请求：先确保已登录；收到 401（比如 token 过期、被移出了家庭）时重新登录并重试一次 */
export async function request<T>(method: HttpMethod, path: string, data?: object): Promise<T> {
  await ensureSession()
  // 401 恢复前后共用一个网络重试额度，不能一次恢复又多等一轮网络重试。
  const budget: RetryBudget = { remaining: 1, sessionAtSend: null }
  let res = await sendWithRetry(method, path, data, budget)
  if (res.statusCode === 401) {
    // 旧请求的 401 可能晚于新会话到达；已经恢复过就直接使用新会话，不再次登录。
    await ensureSession(session === budget.sessionAtSend)
    res = await sendWithRetry(method, path, data, budget)
  }
  return unwrap<T>(res)
}

/** 能解析成 JSON 就解析，不能就原样返回（比如出错时服务器返回的不是 JSON） */
function parseJSON(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch (err) {
    return text
  }
}

/**
 * 用 wx.uploadFile 把一个本地文件传到自己的服务器（multipart 表单，文件字段名是 file）。
 * 只在开发模式下用：云托管模式下图片传到云存储（wx.cloud.uploadFile），不经过我们的接口。
 */
function sendFile(path: string, filePath: string, formData: WechatMiniprogram.IAnyObject): Promise<RawResponse> {
  return new Promise<RawResponse>((resolve, reject) => {
    wx.uploadFile({
      url: `${config.devBaseUrl}/api/v1${path}`,
      filePath,
      name: 'file',
      formData,
      header: devHeader(),
      timeout: 60000, // 图片比普通请求大，手机网络慢时要多等一会儿
      // 和 wx.request 不一样，uploadFile 拿到的 data 是字符串，要自己解析成 JSON
      success: (res) => resolve({ statusCode: res.statusCode, data: parseJSON(res.data) }),
      fail: () => reject(new ApiError(0, 'NETWORK', NETWORK_MESSAGE)),
    })
  })
}

/** 上传文件：和 request 一样，先确保已登录，收到 401 时重新登录并重试一次 */
export async function upload<T>(path: string, filePath: string, formData: WechatMiniprogram.IAnyObject): Promise<T> {
  await ensureSession()
  const activeSession = session
  let res = await sendFile(path, filePath, formData)
  if (res.statusCode === 401) {
    await ensureSession(session === activeSession)
    res = await sendFile(path, filePath, formData)
  }
  return unwrap<T>(res)
}

/** 拼查询参数，值为 undefined 或空字符串的参数会被跳过 */
export function query(params: { [key: string]: string | number | undefined }): string {
  const parts: string[] = []
  Object.keys(params).forEach((key) => {
    const value = params[key]
    if (value === undefined || value === '') return
    parts.push(`${encodeURIComponent(key)}=${encodeURIComponent(String(value))}`)
  })
  return parts.length > 0 ? `?${parts.join('&')}` : ''
}
