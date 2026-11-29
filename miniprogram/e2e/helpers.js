// 界面自动化测试的公共工具：启动测试用的后端、打开微信开发者工具、替换几个微信接口、等待页面变化。
// 用的是微信官方的 miniprogram-automator：它通过开发者工具的自动化接口操作小程序，用法和 Puppeteer 类似。
// 运行前的准备见 README「界面自动化测试」。
const { execFileSync, spawn } = require('node:child_process')
const http = require('node:http')
const path = require('node:path')
const automator = require('miniprogram-automator')

const MINIPROGRAM_DIR = path.resolve(__dirname, '..')
const SERVER_DIR = path.resolve(__dirname, '../../server')
// 测试用的后端单独起一个：端口、数据库都和开发用的分开，不会动到你自己的数据
const PORT = Number(process.env.E2E_PORT || 8091)
const BASE_URL = `http://127.0.0.1:${PORT}`

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

/** 每 200 毫秒检查一次，直到 check() 返回真值并把这个值返回；超时报错，what 说明在等什么 */
async function waitUntil(check, what, timeout = 10000) {
  const deadline = Date.now() + timeout
  for (;;) {
    const value = await check()
    if (value) return value
    if (Date.now() > deadline) throw new Error(`等待超时：${what}`)
    await sleep(200)
  }
}

function healthy() {
  return new Promise((resolve) => {
    http
      .get(`${BASE_URL}/healthz`, (res) => {
        res.resume() // 不需要响应内容，但要读完，连接才会释放
        resolve(res.statusCode === 200)
      })
      .on('error', () => resolve(false))
  })
}

/** 编译并启动测试用的后端，等它能响应 /healthz 后返回子进程 */
async function startServer() {
  // 端口上已经有服务的话，可能是上次没退出的旧版本，测出来的结果不可信
  if (await healthy()) throw new Error(`端口 ${PORT} 已经被占用，先停掉它，或者用 E2E_PORT 换一个端口`)
  const bin = path.join(SERVER_DIR, 'bin/e2e-server')
  execFileSync('go', ['build', '-o', bin, './cmd/server'], { cwd: SERVER_DIR, stdio: 'inherit' })
  const env = Object.assign({}, process.env, {
    APP_ENV: 'dev',
    PORT: String(PORT),
    MYSQL_ADDRESS: process.env.E2E_MYSQL_ADDRESS || '127.0.0.1:3307',
    MYSQL_USERNAME: process.env.E2E_MYSQL_USERNAME || 'root',
    MYSQL_PASSWORD: process.env.E2E_MYSQL_PASSWORD || 'catkeeper-dev',
    MYSQL_DATABASE: 'cat_keeper_e2e', // 库不存在时后端会自动创建并迁移
    // 测试上传的图片放在 server/bin 下（不进代码库），不和开发时存在 data/uploads 里的照片混在一起
    UPLOAD_DIR: path.join(SERVER_DIR, 'bin/e2e-uploads'),
    // 不开微信登录、不推送消息：测试里的身份用 X-Dev-OpenID 模拟（见 useIdentity）。
    // 显式清空，免得从终端里继承了 .env 的值
    WX_APPID: '',
    WX_APPSECRET: '',
    SESSION_SECRET: '',
    WX_ENV_ID: '',
    WX_REMINDER_TEMPLATE_ID: '',
  })
  const proc = spawn(bin, [], { env, stdio: ['ignore', 'ignore', 'inherit'] })
  try {
    await waitUntil(async () => {
      if (proc.exitCode !== null) throw new Error(`测试后端退出了，退出码 ${proc.exitCode}`)
      return healthy()
    }, '测试后端启动', 30000)
  } catch (err) {
    proc.kill()
    throw err
  }
  return proc
}

/** 打开开发者工具并连上自动化接口（开发者工具没开时会自动打开） */
function launchMiniProgram() {
  return automator.launch({ projectPath: MINIPROGRAM_DIR })
}

/**
 * 让小程序以 openid 的身份请求测试后端。
 * 小程序代码里写的是电脑的局域网地址，并用 wx.login 真实登录。测试时把 wx.request、wx.uploadFile 换掉：
 * 地址换成测试后端，去掉 token，改带 X-Dev-OpenID；/login 换成 /session，再包装成 /login 的响应格式。
 * 这样测试不依赖真实的微信登录，也碰不到开发用的后端和数据。
 *
 * mockWxMethod 的用法（试出来的，文档写得不清楚）：
 * - 函数会被转成字符串、放到小程序里执行，所以函数里不能用外面的变量，要用的值放在后面的参数里传进去，
 *   会接在原来的调用参数后面（这里是 base、openid）；
 * - 函数的返回值（或者它返回的 Promise 的结果）就是这次调用的结果，由自动化框架交给调用方的 success 回调或 Promise，
 *   函数自己不要再去调 options.success；
 * - this.origin 是原来的 wx.request，传自己的 success、fail 进去拿真实的响应。
 */
async function useIdentity(miniProgram, openid) {
  await miniProgram.mockWxMethod('login', { code: 'e2e', errMsg: 'login:ok' })
  await miniProgram.mockWxMethod(
    'request',
    function (options, base, openid) {
      var self = this
      var url = options.url.replace(/^https?:\/\/[^/]+/, base)
      var isLogin = /\/api\/v1\/login$/.test(url)
      var header = Object.assign({}, options.header, { 'X-Dev-OpenID': openid })
      delete header.Authorization
      return new Promise(function (resolve, reject) {
        self.origin({
          url: isLogin ? url.replace(/\/login$/, '/session') : url,
          method: options.method,
          data: isLogin ? undefined : options.data,
          header: header,
          timeout: options.timeout,
          success: function (res) {
            if (isLogin && res.statusCode === 200) res.data = { token: 'e2e', me: res.data }
            resolve(res)
          },
          fail: reject,
        })
      })
    },
    BASE_URL,
    openid,
  )
  // 上传图片的 wx.uploadFile 也一样：地址换成测试后端，改带 X-Dev-OpenID
  await miniProgram.mockWxMethod(
    'uploadFile',
    function (options, base, openid) {
      var self = this
      var header = Object.assign({}, options.header, { 'X-Dev-OpenID': openid })
      delete header.Authorization
      return new Promise(function (resolve, reject) {
        self.origin({
          url: options.url.replace(/^https?:\/\/[^/]+/, base),
          filePath: options.filePath,
          name: options.name,
          formData: options.formData,
          header: header,
          timeout: options.timeout,
          success: resolve,
          fail: reject,
        })
      })
    },
    BASE_URL,
    openid,
  )
}

// 一张 1×1 的 PNG。开发者工具里的 wx.compressImage 要能真的解码，所以用一张完整的图片，不能只有文件头
const TINY_PNG =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=='

/**
 * 之后调用 wx.chooseMedia 时，直接当作选了一张图片（选图要在真机上点，测试里点不了）。
 * 先把图片写进小程序的用户目录，wx.chooseMedia 返回这张图片的路径
 */
async function mockChooseImage(miniProgram) {
  const filePath = await miniProgram.evaluate(function (b64) {
    var p = wx.env.USER_DATA_PATH + '/e2e-photo.png'
    wx.getFileSystemManager().writeFileSync(p, b64, 'base64')
    return p
  }, TINY_PNG)
  await miniProgram.mockWxMethod('chooseMedia', {
    type: 'image',
    tempFiles: [{ tempFilePath: filePath, size: 70, fileType: 'image' }],
    errMsg: 'chooseMedia:ok',
  })
}

/** 之后弹操作菜单时，直接当作选了第 index 项（不弹出真的菜单） */
function answerActionSheet(miniProgram, index) {
  return miniProgram.mockWxMethod('showActionSheet', { tapIndex: index, errMsg: 'showActionSheet:ok' })
}

/** 之后弹确认框时，直接当作点了「确定」（ok 为 true）或「取消」 */
function answerModal(miniProgram, ok) {
  return miniProgram.mockWxMethod('showModal', { confirm: ok, cancel: !ok, errMsg: 'showModal:ok' })
}

/** 测试里替换过的微信接口，跑完都换回原来的 */
async function restoreWx(miniProgram) {
  const names = ['request', 'login', 'uploadFile', 'showActionSheet', 'showModal', 'chooseMedia', 'saveImageToPhotosAlbum']
  for (const name of names) {
    await miniProgram.restoreWxMethod(name)
  }
}

/** 测试会改本地缓存里的几个键（当前的猫、问过称呼），先记下原来的值，返回一个恢复原样的函数 */
async function saveStorage(miniProgram, keys) {
  const saved = {}
  for (const key of keys) saved[key] = await miniProgram.callWxMethod('getStorageSync', key)
  return async () => {
    for (const key of keys) {
      if (saved[key] === '') await miniProgram.callWxMethod('removeStorageSync', key)
      else await miniProgram.callWxMethod('setStorageSync', key, saved[key])
    }
  }
}

/** 等到当前页面是 pagePath（比如 'pages/home/index'），返回这个页面 */
function waitForPage(miniProgram, pagePath) {
  return waitUntil(async () => {
    const page = await miniProgram.currentPage()
    return page && page.path === pagePath ? page : null
  }, `打开 ${pagePath}`)
}

/** 找到标签文字是 label 的那一行（.cell），返回它里面的输入框 */
async function inputByLabel(page, label) {
  for (const cell of await page.$$('.cell')) {
    const labelEl = await cell.$('.cell__label')
    if (labelEl && (await labelEl.text()) === label) return cell.$('input')
  }
  throw new Error(`找不到「${label}」输入框`)
}

/** 直接调测试后端的接口（比如生成邀请码），返回解析后的 JSON；状态码不是 2xx 时报错 */
function apiCall(openid, method, apiPath, body) {
  const payload = body === undefined ? '' : JSON.stringify(body)
  return new Promise((resolve, reject) => {
    const req = http.request(
      `${BASE_URL}/api/v1${apiPath}`,
      { method, headers: { 'Content-Type': 'application/json', 'X-Dev-OpenID': openid } },
      (res) => {
        let text = ''
        res.setEncoding('utf8')
        res.on('data', (chunk) => (text += chunk))
        res.on('end', () => {
          if (res.statusCode >= 300) reject(new Error(`${method} ${apiPath} 返回 ${res.statusCode}：${text}`))
          else resolve(text ? JSON.parse(text) : null)
        })
      },
    )
    req.on('error', reject)
    req.end(payload)
  })
}

/** 不带身份 GET 一个地址（比如图片），返回状态码和 Content-Type */
function fetchHead(url) {
  return new Promise((resolve, reject) => {
    http
      .get(url, (res) => {
        res.resume()
        resolve({ status: res.statusCode, type: res.headers['content-type'] || '' })
      })
      .on('error', reject)
  })
}

/** 今天往后 days 天、再往后 years 年的日期，'YYYY-MM-DD'（按本机时间，和小程序里算「今天」的方式一样） */
function dateAfter(days, years = 0) {
  const d = new Date()
  d.setHours(12) // 用中午，避免夏令时之类的问题把日期算偏一天
  d.setFullYear(d.getFullYear() + years)
  d.setDate(d.getDate() + days)
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

module.exports = {
  startServer,
  launchMiniProgram,
  useIdentity,
  answerActionSheet,
  answerModal,
  mockChooseImage,
  restoreWx,
  saveStorage,
  waitUntil,
  waitForPage,
  inputByLabel,
  apiCall,
  fetchHead,
  dateAfter,
}
