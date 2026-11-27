import { config } from '../config'

/** 配置了云托管环境才能上传图片（本地开发模式默认没有） */
export function canUploadImages(): boolean {
  return config.envId !== ''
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
 * 压缩并上传一张本地图片到云托管对象存储，返回 fileID（cloud:// 开头）。
 * 接口里只传 fileID 不传图片：callContainer 的请求体上限是 100KB，放不下图片。
 */
export async function uploadImage(localPath: string, dir: 'records' | 'avatars'): Promise<string> {
  const compressed = await wx.compressImage({ src: localPath, quality: 80 })
  const res = await wx.cloud.uploadFile({
    cloudPath: `${dir}/${randomName()}.jpg`,
    filePath: compressed.tempFilePath,
  })
  return res.fileID
}

/** 判断一个图片地址是已经上传过的（cloud://）还是本地临时文件 */
export function isUploaded(src: string): boolean {
  return src.indexOf('cloud://') === 0
}
