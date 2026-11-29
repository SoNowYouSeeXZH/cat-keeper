import { config } from './config'
import { ensureSession } from './utils/request'

const DISPLAY_FONT_FAMILY = 'CatKeeperRound'
const DISPLAY_FONT_SOURCE =
  'url("https://cdn.jsdelivr.net/npm/@fontpkg/maoken-zhuyuan-ti@1.0.0/%E7%8C%AB%E5%95%83%E7%8F%A0%E5%9C%86%E4%BD%93%20MaokenZhuyuanTi.ttf")'

App({
  onLaunch() {
    // 展示字体加载失败时会自动回退到 app.scss 里的系统字体，不影响启动和正文阅读。
    wx.loadFontFace({
      family: DISPLAY_FONT_FAMILY,
      source: DISPLAY_FONT_SOURCE,
      global: true,
      desc: {
        weight: '400',
      },
      fail: () => undefined,
    })

    // callContainer 和上传图片都要先初始化云能力；本地开发模式没有云环境就跳过
    if (config.envId) {
      wx.cloud.init({ env: config.envId, traceUser: false })
    }
    // 启动时先登录。失败也没关系：页面里的请求会再次调用 ensureSession，并在那里提示错误
    ensureSession().catch(() => undefined)
  },
})
