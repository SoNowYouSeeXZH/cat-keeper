import { api } from './api'
import { confirm, isCancel, showError, showSuccess } from './ui'

/** 删除记录前再确认一次。记录详情页的「删除」按钮和长按菜单里的「删除」共用这句话 */
export function confirmDeleteRecord(): Promise<boolean> {
  return confirm('删除后照片也会一起删除，不能恢复。确定删除这条记录吗？', '删除', true)
}

/**
 * 长按一条记录：弹出「编辑 / 删除」。记录页的时间线和首页「最近记录」共用。
 * 编辑会打开编辑页，回来时页面的 onShow 会刷新；返回 true 表示记录被删掉了，调用方要刷新列表。
 */
export async function openRecordActions(id: number): Promise<boolean> {
  try {
    const { tapIndex } = await wx.showActionSheet({ itemList: ['编辑', '删除'] })
    if (tapIndex === 0) {
      wx.navigateTo({ url: `/pages/record-edit/index?id=${id}` })
    } else if (tapIndex === 1 && (await confirmDeleteRecord())) {
      await api.deleteRecord(id)
      showSuccess('已删除')
      return true
    }
  } catch (err) {
    // 点了操作菜单外面、关掉了菜单也会走到这里，这种情况不提示
    if (!isCancel(err)) showError(err)
  }
  return false
}
