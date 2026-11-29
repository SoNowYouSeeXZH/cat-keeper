import { config } from '../config'
import { ApiErrorBody, LoginResult, Me } from '../types/api'

/** 小程序的 wx.request 和 callContainer 都不支持 PATCH，所以只有这四种 */
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE'

/** 接口错误。code 是后端的错误码（网络问题时是 NETWORK），message 可以直接展示给用户 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

interface RawResponse {
  statusCode: number
  data: unknown
}

const NETWORK_MESSAGE = '网络不太好，稍后再试'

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
  // object 转成微信 API 要求的类型；我们传的都是普通的 JSON 对象
  const body = data as WechatMiniprogram.IAnyObject | undefined

  if (config.devMode) {
    return new Promise<RawResponse>((resolve, reject) => {
      wx.request({
        url: config.devBaseUrl + url,
        method,
        data: body,
        header: devHeader(),
        timeout: 10000,
        success: (res) => resolve({ statusCode: res.statusCode, data: res.data }),
        fail: () => reject(new ApiError(0, 'NETWORK', NETWORK_MESSAGE)),
      })
    })
  }

  return wx.cloud
    .callContainer({
      config: { env: config.envId },
      path: url,
      method,
      data: body,
      header: { 'X-WX-SERVICE': config.serviceName },
    })
    .then((res): RawResponse => ({ statusCode: res.statusCode, data: res.data as unknown }))
    .catch((): never => {
      throw new ApiError(0, 'NETWORK', NETWORK_MESSAGE)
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
    throw new ApiError(res.statusCode, res.data.code, res.data.message)
  }
  throw new ApiError(res.statusCode, `HTTP_${res.statusCode}`, '服务器开小差了，请稍后再试')
}

/** 只有 GET 在网络出错时自动重试一次：GET 不改数据，重试安全；POST 重试可能重复创建 */
async function sendWithRetry(method: HttpMethod, path: string, data?: object): Promise<RawResponse> {
  try {
    return await send(method, path, data)
  } catch (err) {
    if (method !== 'GET') throw err
    return send(method, path, data)
  }
}

let session: Promise<Me> | null = null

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
  if (!session || force) {
    const task = config.devMode && config.devWxLogin ? login() : send('POST', '/session').then((res) => unwrap<Me>(res))
    session = task
    // 登录失败时清掉缓存，下次请求会重新登录
    task.catch(() => {
      if (session === task) session = null
    })
  }
  return session
}

/** 业务请求：先确保已登录；收到 401（比如 token 过期、被移出了家庭）时重新登录并重试一次 */
export async function request<T>(method: HttpMethod, path: string, data?: object): Promise<T> {
  await ensureSession()
  let res = await sendWithRetry(method, path, data)
  if (res.statusCode === 401) {
    await ensureSession(true)
    res = await sendWithRetry(method, path, data)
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
  let res = await sendFile(path, filePath, formData)
  if (res.statusCode === 401) {
    await ensureSession(true)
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
