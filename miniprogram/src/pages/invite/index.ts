import { InviteStatus } from '../../types/api'
import { api } from '../../utils/api'
import { ApiError } from '../../utils/request'
import { showSuccess } from '../../utils/ui'
import { PageCustom, PageData } from './index.type'

// 邀请各种状态下显示的提示
const STATUS_MESSAGES: { [key in InviteStatus | 'invalid']: string } = {
  valid: '',
  expired: '邀请已过期，请让家人重新邀请',
  used: '这个邀请已经被使用了，请让家人重新邀请',
  joined: '你已经在这个家庭里了',
  invalid: '邀请不存在',
}

Page<PageData, PageCustom>({
  data: {
    token: '',
    loaded: false,
    status: 'invalid',
    householdName: '',
    inviterName: '',
    message: '',
    joining: false,
  },

  // 从家人分享的卡片进入：/pages/invite/index?token=xxx
  onLoad(query) {
    this.setData({ token: query.token || '' })
    this.__load()
  },

  async __load() {
    try {
      const p = await api.previewInvite(this.data.token)
      this.setData({
        loaded: true,
        status: p.status,
        householdName: p.household_name,
        inviterName: p.inviter_name,
        message: STATUS_MESSAGES[p.status],
      })
    } catch (err) {
      const message = err instanceof ApiError ? err.message : STATUS_MESSAGES.invalid
      this.setData({ loaded: true, status: 'invalid', message })
    }
  },

  async __onJoin() {
    if (this.data.joining) return
    this.setData({ joining: true })
    try {
      await api.joinHousehold(this.data.token)
      showSuccess('已加入')
      // reLaunch 关闭所有页面再打开首页，首页会按新家庭重新加载
      setTimeout(() => wx.reLaunch({ url: '/pages/home/index' }), 600)
    } catch (err) {
      // 这里的错误提示可能比较长（比如「你当前的家庭里已有猫咪…」），用弹窗而不是 toast，避免显示不全
      wx.showModal({
        title: '没能加入',
        content: err instanceof ApiError ? err.message : '出错了，请稍后再试',
        showCancel: false,
      })
      this.setData({ joining: false })
    }
  },

  __onGoHome() {
    wx.switchTab({ url: '/pages/home/index' })
  },
})
