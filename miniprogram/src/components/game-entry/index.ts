import { config } from '../../config'
import { isCancel } from '../../utils/ui'

interface GameData {
  name: string
  entryText: string
  opening: boolean
}

interface GameMethods extends WechatMiniprogram.Component.MethodOption {
  __onOpen(): Promise<void>
}

interface GameInstance {
  __disposed: boolean
}

// 两个页面复用同一个入口；不依赖登录或数据库，服务冷启动时也能打开游戏。
Component<GameData, {}, GameMethods, [], GameInstance>({
  data: {
    name: config.miniGame.name,
    entryText: config.miniGame.entryText,
    opening: false,
  },
  lifetimes: {
    created() {
      this.__disposed = false
    },
    detached() {
      // 页面已关闭时，不再处理迟到的跳转结果或更新组件。
      this.__disposed = true
    },
  },
  methods: {
    async __onOpen() {
      if (this.__disposed || this.data.opening) return
      this.setData({ opening: true })
      try {
        // 必须在点击事件里直接调用；不传 path，就从小游戏默认入口启动。
        // 不传 extraData，避免把日记簿的用户或猫咪资料交给另一个应用。
        await wx.navigateToMiniProgram({
          appId: config.miniGame.appId,
          envVersion: 'release',
        })
      } catch (err) {
        // 微信会弹确认框，用户取消不是故障，不额外打扰。
        if (this.__disposed || isCancel(err)) return
        console.warn('打开小游戏失败', { appId: config.miniGame.appId })
        wx.showToast({ title: '暂时打不开小游戏，请稍后再试', icon: 'none' })
      } finally {
        if (!this.__disposed) this.setData({ opening: false })
      }
    },
  },
})
