import { config } from '../config'
import { api } from './api'

/**
 * 请求「待办提醒」订阅授权。用户每点一次「允许」，后端就多一次给他推送提醒的机会。
 *
 * 注意：wx.requestSubscribeMessage 必须由用户点击直接触发。
 * 所以要在点击事件处理函数里「第一句」就调用它，不能放在 await 之后，否则微信会报错。
 * 这个函数不等待结果（不返回 Promise），授权与否都不影响后面的保存。
 */
export function requestReminderSubscribe(): void {
  const tmplId = config.reminderTemplateId
  if (!tmplId) return
  wx.requestSubscribeMessage({
    tmplIds: [tmplId],
    success: (res) => {
      if (res[tmplId] === 'accept') {
        // 上报失败只是少一次推送机会，不打扰用户
        api.acceptSubscription(tmplId).catch(() => undefined)
      }
    },
    fail: () => undefined, // 用户关掉了订阅消息总开关等情况，忽略即可
  })
}

/**
 * 「我的」页的「存一次推送」：弹出订阅授权，用户允许后上报，返回现在还能推送几次；没有允许时返回 null。
 * 和上面一样，必须在点击事件里第一句就调用。Promise 的执行函数是同步运行的，
 * 所以 wx.requestSubscribeMessage 仍然是在点击里直接调用的。
 */
export function addReminderCredit(): Promise<number | null> {
  const tmplId = config.reminderTemplateId
  return new Promise((resolve, reject) => {
    if (!tmplId) {
      resolve(null)
      return
    }
    wx.requestSubscribeMessage({
      tmplIds: [tmplId],
      success: (res) => {
        if (res[tmplId] !== 'accept') {
          resolve(null)
          return
        }
        api.acceptSubscription(tmplId).then((r) => resolve(r.remaining), reject)
      },
      fail: reject,
    })
  })
}
