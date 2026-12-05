import { config } from '../config'
import { ApiError, upload } from './request'
import { confirm } from './ui'

/**
 * 能不能上传图片：配置了云托管环境时传到云存储；本地开发模式（devMode）下传到自己的服务器，图片存在电脑上
 */
export function canUploadImages(): boolean {
  return config.envId !== '' || config.devMode
}

/** 让用户选图（相册或拍照），返回本地临时路径，此时还没有上传 */
export async function chooseImages(count: number): Promise<string[]> {
  const res = await wx.chooseMedia({
    count,
    mediaType: ['image'],
    sizeType: ['compressed'],
    sourceType: ['album', 'camera'],
  })
  return res.tempFiles.map((f) => f.tempFilePath)
}

/** 随机文件名：时间戳 + 随机串，两个人同时上传也不会重名 */
function randomName(): string {
  return `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 10)}`
}

/**
 * 压缩并上传一张本地图片，返回保存记录、猫咪资料时要提交的图片地址：
 * - 配置了云托管环境：传到云存储，返回 fileID（cloud:// 开头）。接口里只传 fileID 不传图片：callContainer 的请求体上限是 100KB，放不下图片。
 * - 没有云环境（本地开发模式）：传到自己的服务器（POST /files），返回能直接显示的地址（http://电脑的地址/files/...）。
 */
export async function uploadImage(
  localPath: string,
  dir: 'records' | 'avatars',
  shouldContinue: () => boolean = () => true,
): Promise<string> {
  // 部分页面关闭后不再需要上传。压缩前后各检查一次，避免迟到的压缩结果产生孤立文件。
  if (!shouldContinue()) throw new ApiError(0, 'UPLOAD_CANCELLED', '已取消上传')
  // 压缩失败多半是图片格式打不开：比如在电脑上选了 iPhone 拍的 HEIC 照片，开发者工具解不开它。
  // 换成说得清楚的提示，不然页面上只会显示笼统的「出错了，请稍后再试」
  const compressed = await wx.compressImage({ src: localPath, quality: 80 }).catch((): never => {
    throw new ApiError(0, 'IMAGE_UNSUPPORTED', '这张图片打不开，换一张 JPG 或 PNG 格式的照片试试')
  })
  if (!shouldContinue()) throw new ApiError(0, 'UPLOAD_CANCELLED', '已取消上传')
  if (!config.envId) {
    const res = await upload<{ file_id: string }>('/files', compressed.tempFilePath, { kind: dir })
    return res.file_id
  }
  const res = await wx.cloud.uploadFile({
    cloudPath: `${dir}/${randomName()}.jpg`,
    filePath: compressed.tempFilePath,
  })
  return res.fileID
}

// 自己的服务器返回的图片地址：http://主机/files/类别/32 位十六进制.扩展名。
// 写得这么严格，是为了不把本地临时文件认成已上传的：开发者工具里临时文件的路径也是 http:// 开头（比如 http://tmp/xxx.jpg）
const SERVER_FILE = /^https?:\/\/[^/]+\/files\/(records|avatars)\/[0-9a-f]{32}\.(jpg|png|webp)$/

/** 判断一个图片地址是已经上传过的（云存储的 cloud://，或者自己服务器上的图片），还是刚选的本地临时文件 */
export function isUploaded(src: string): boolean {
  return src.indexOf('cloud://') === 0 || SERVER_FILE.test(src)
}

// 同时进行的下载最多 3 个：wx.request、wx.uploadFile、wx.downloadFile 合起来最多 10 个同时进行，
// 一页缩略图一次全发出去，可能把接口请求挤掉。多出来的排队，前面的下完一个再开始下一个
const MAX_DOWNLOADS = 3
let running = 0
const waiting: (() => void)[] = []

function acquireSlot(): Promise<void> {
  if (running < MAX_DOWNLOADS) {
    running++
    return Promise.resolve()
  }
  return new Promise((resolve) => waiting.push(resolve))
}

function releaseSlot(): void {
  const next = waiting.shift()
  if (next) next() // 名额直接交给排队的下一个，running 不变
  else running--
}

/** 用 wx.downloadFile 把一张网络图片下载成本地临时文件。downloadFile 返回的是任务对象而不是 Promise，所以自己包一层 */
async function download(url: string): Promise<string> {
  await acquireSlot()
  try {
    return await new Promise<string>((resolve, reject) => {
      wx.downloadFile({
        url,
        success: (res) => (res.statusCode === 200 ? resolve(res.tempFilePath) : reject(new Error(`HTTP ${res.statusCode}`))),
        fail: reject,
      })
    })
  } finally {
    releaseSlot()
  }
}

// 下载过的图片：服务器上的地址 → 本地临时文件。模块里的变量整个小程序共用，同一张图每次打开小程序只下载一次
const downloaded: { [url: string]: Promise<string> } = {}

/**
 * 把图片地址换成页面上能显示的地址。
 * 自己服务器上的图片（http://电脑的地址/files/...）在 iPhone 上直接给 <image> 用是显示不出来的：iOS 不显示 http 的网络图片，
 * 开发者工具里却一切正常。所以先用 wx.downloadFile 下载成本地临时文件再显示（打开了开发调试时，它和 wx.request 一样能走 http）。
 * 云存储的 cloud://、本地临时文件、空字符串原样返回。下载失败时返回原地址，下次显示时再重新下载。
 */
export function displayImage(src: string): Promise<string> {
  if (!SERVER_FILE.test(src)) return Promise.resolve(src)
  if (!downloaded[src]) {
    downloaded[src] = download(src).catch((err) => {
      console.warn('下载图片失败', src, err)
      delete downloaded[src]
      return src
    })
  }
  return downloaded[src]
}

/** 一组图片地址都换成能显示的地址，顺序不变 */
export function displayImages(srcs: string[]): Promise<string[]> {
  return Promise.all(srcs.map(displayImage))
}

/**
 * 把一张已上传的照片保存到手机相册，保存成功返回 true。
 * wx.saveImageToPhotosAlbum 只认本地文件，所以先换成本地文件：自己服务器上的用 displayImage 下载（和页面显示共用一份），
 * 云存储的用 wx.cloud.downloadFile。
 * 第一次保存时微信会问用户「是否允许保存到相册」；用户拒绝过之后不会再问，只能去设置页打开。
 */
export async function saveImageToAlbum(src: string): Promise<boolean> {
  try {
    const filePath =
      src.indexOf('cloud://') === 0 ? (await wx.cloud.downloadFile({ fileID: src })).tempFilePath : await displayImage(src)
    // 还是服务器上的地址，说明刚才没下载下来
    if (SERVER_FILE.test(filePath)) throw new ApiError(0, 'DOWNLOAD_FAILED', '照片下载失败，请稍后再试')
    await wx.saveImageToPhotosAlbum({ filePath })
    return true
  } catch (err) {
    const e = (err || {}) as { errMsg?: string; errno?: number }
    const msg = e.errMsg || ''
    // 112：小程序后台的《用户隐私保护指引》没声明「相册（仅写入）权限」，微信直接不让调用
    if (e.errno === 112) throw new ApiError(0, 'PRIVACY_NOT_DECLARED', '小程序还没声明相册权限，暂时不能保存照片')
    // 104：用户没同意隐私保护指引
    if (e.errno === 104) throw new ApiError(0, 'PRIVACY_NOT_AUTHORIZED', '同意隐私保护指引后才能保存照片')
    // 用户拒绝过写入相册（「auth deny」或「auth denied」）：微信不会再弹授权框，引导去设置页打开
    if (msg.indexOf('auth den') >= 0) {
      if (await confirm('保存照片需要允许小程序写入相册，去设置里打开吗？', '去设置')) wx.openSetting()
      return false
    }
    throw err
  }
}
