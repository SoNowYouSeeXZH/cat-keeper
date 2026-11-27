import { api } from './api'
import { today } from './date'

// tabBar 里的位置：0 首页、1 记录、2 我的
const HOME_TAB = 0
const MINE_TAB = 2

/**
 * 设置 tab 上的红色数字角标，n 为 0 时去掉。
 * 微信只允许在 tab 页（首页、记录、我的）里调用；在别的页面调用会失败，这里忽略失败。
 */
function setBadge(index: number, n: number): void {
  if (n > 0) {
    // 角标最多显示 4 个字，超过 99 写成 99+
    wx.setTabBarBadge({ index, text: n > 99 ? '99+' : String(n), fail: () => undefined })
  } else {
    wx.removeTabBarBadge({ index, fail: () => undefined })
  }
}

/** 「首页」tab：今天到期和已经逾期的待办提醒有几件 */
export function setTodoBadge(n: number): void {
  setBadge(HOME_TAB, n)
}

/** 「我的」tab：有几条未读消息 */
export function setUnreadBadge(n: number): void {
  setBadge(MINE_TAB, n)
}

/**
 * 重新查待办数和未读数，更新两个 tab 角标，并把两个数返回（「我的」页还要显示未读数）。
 * 查不到时角标保持原样，返回 null。
 */
export function refreshBadges(): Promise<{ todo: number; unread: number } | null> {
  return Promise.all([api.listReminders({ until: today() }), api.unreadMessages()])
    .then(([due, unread]) => {
      setTodoBadge(due.length)
      setUnreadBadge(unread)
      return { todo: due.length, unread }
    })
    .catch(() => null)
}
