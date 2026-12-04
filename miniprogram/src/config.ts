/**
 * 小程序配置。开通云托管、选好订阅消息模板之后，在这里填写对应的值。
 */
export const config = {
  /**
   * 开发模式：请求走 wx.request 发到本机的 Go 服务（devBaseUrl），怎么确定身份见 devWxLogin。
   * 开发者工具里要勾选「详情 → 本地设置 → 不校验合法域名」。部署到云托管后改成 false。
   */
  devMode: false,
  /**
   * 本机 Go 服务地址，用电脑的局域网 IP：真机预览时 127.0.0.1 指的是手机自己。
   * 换了网络 IP 会变，用 `ipconfig getifaddr en0` 查。手机要和电脑连同一个 Wi-Fi，
   * 预览时还要在小程序右上角「··· → 开发调试」里打开调试，否则微信会校验域名，请求会被拦掉。
   */
  devBaseUrl: 'http://192.168.21.115:8090',
  /**
   * 开发模式下怎么确定「你是谁」：
   * - true：用 wx.login 换真实的微信身份，每个人是自己的账号。体验版给家人用时打开；后端要配置 WX_APPSECRET。
   * - false：用 X-Dev-OpenID 模拟身份，「我的」页可以切换模拟用户，用来一个人在开发者工具里测试邀请家人。
   */
  devWxLogin: true,
  /** 模拟身份时默认的用户（devWxLogin 为 false 时才用到） */
  devOpenId: 'dev-owner',

  /** 云托管环境 ID。为空时不初始化云能力；开发模式下图片改传到自己的服务器（存在电脑上） */
  envId: 'prod-d4gpoaw6a3d9279f6',
  /** 云托管服务名，和控制台里的服务名一致 */
  serviceName: 'golang-6v1z',
  /** 「待办提醒」订阅消息模板 ID，和后端的 WX_REMINDER_TEMPLATE_ID 一致。为空时不弹订阅授权 */
  reminderTemplateId: '',
  /** 游戏是独立的微信应用；这里填目标 AppID，不要替换日记簿自身的 AppID。 */
  miniGame: {
    name: '罗小小拼拼豆',
    appId: 'wxe27b68162a39cd9a',
    entryText: '猫咪休息了吗，我们也玩一会儿？',
  },
}
