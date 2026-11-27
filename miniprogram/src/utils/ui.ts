import { Pet } from '../types/api'
import { ApiError } from './request'
import { theme } from './theme'

const CURRENT_PET_KEY = 'currentPetId'

/** 上次选中的猫（存在本地缓存里，各页面共用） */
export function getCurrentPetId(): number {
  const saved: unknown = wx.getStorageSync(CURRENT_PET_KEY)
  return typeof saved === 'number' ? saved : 0
}

export function setCurrentPetId(id: number): void {
  wx.setStorageSync(CURRENT_PET_KEY, id)
}

/** 从猫咪列表里选出当前的猫：上次选的还在就用它，否则用第一只；一只都没有返回 null */
export function pickCurrentPet(pets: Pet[]): Pet | null {
  if (pets.length === 0) return null
  const saved = getCurrentPetId()
  const found = pets.find((p) => p.id === saved)
  const pet = found || pets[0]
  setCurrentPetId(pet.id)
  return pet
}

const PROFILE_PROMPTED_KEY = 'profilePrompted'

/**
 * 首页请用户设置称呼的弹窗只弹一次：用户保存或点了「以后再说」之后，把他的用户 id 记在本地缓存里。
 * 记的是用户 id 而不是 true：同一台手机换了账号（比如注销后重新开始）还会再问一次。
 */
export function profilePrompted(userId: number): boolean {
  return wx.getStorageSync(PROFILE_PROMPTED_KEY) === userId
}

export function markProfilePrompted(userId: number): void {
  wx.setStorageSync(PROFILE_PROMPTED_KEY, userId)
}

/** 弹出错误提示。业务错误显示后端给的中文提示，其他错误显示通用提示 */
export function showError(err: unknown): void {
  const message = err instanceof ApiError ? err.message : '出错了，请稍后再试'
  wx.showToast({ title: message, icon: 'none', duration: 2500 })
}

/** 判断是不是用户主动取消（选图时点了取消、关掉了操作菜单），这种情况不用提示错误 */
export function isCancel(err: unknown): boolean {
  const msg = (err as { errMsg?: unknown } | null)?.errMsg
  return typeof msg === 'string' && msg.indexOf('cancel') >= 0
}

/** 成功提示 */
export function showSuccess(title: string): void {
  wx.showToast({ title, icon: 'success' })
}

/** 返回上一页；如果是从分享卡片直接打开的（没有上一页），就回首页 */
export function goBack(): void {
  if (getCurrentPages().length > 1) {
    wx.navigateBack()
  } else {
    wx.switchTab({ url: '/pages/home/index' })
  }
}

/** 名字的第一个字，没有头像时显示在圆圈里。Array.from 按字符拆分，emoji 也不会被拆坏 */
export function initialOf(name: string): string {
  return Array.from(name)[0] || '喵'
}

/** 确认框，返回用户是否点了确定 */
export function confirm(content: string, confirmText = '确定', danger = false): Promise<boolean> {
  return new Promise((resolve) => {
    wx.showModal({
      title: '提示',
      content,
      confirmText,
      // 危险操作（删除、移除）用红色按钮提醒用户
      confirmColor: danger ? theme.danger : theme.primary,
      success: (res) => resolve(res.confirm),
      fail: () => resolve(false),
    })
  })
}
