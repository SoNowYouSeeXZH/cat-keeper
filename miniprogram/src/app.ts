import { config } from './config'
import { ensureSession } from './utils/request'

App({
  onLaunch() {
    // callContainer 和上传图片都要先初始化云能力；本地开发模式没有云环境就跳过
    if (config.envId) {
      wx.cloud.init({ env: config.envId, traceUser: false })
    }
    // 启动时先登录。失败也没关系：页面里的请求会再次调用 ensureSession，并在那里提示错误
    ensureSession().catch(() => undefined)
  },
})
