import { RecordType, Reminder, ReminderStatus } from '../types/api'
import { api } from './api'
import { dateBlock, daysBetween, dueLabel, today } from './date'
import { typeIcon } from './format'
import { confirm, isCancel, showError, showSuccess } from './ui'

/** 提醒列表里的一行。首页的待办提醒和「全部提醒」页共用 */
export interface ReminderItem {
  id: number
  petId: number
  petName: string
  type: RecordType
  /** 类型图标，首页「今天要做」用 */
  icon: string
  title: string
  status: ReminderStatus
  /** 待办的显示「3 天后」「逾期 2 天」；已完成、已取消的显示状态，不是今年的再带上年份 */
  dueText: string
  /** 决定日期块的颜色：逾期红色、今天主题色，其他（包括已完成、已取消）灰色 */
  state: 'overdue' | 'today' | 'later'
  month: string
  day: string
  /** 完成时记的那条记录，点开能看详情；没有时是 0 */
  doneRecordId: number
}

export function toReminderItem(r: Reminder): ReminderItem {
  const block = dateBlock(r.due_on)
  let dueText = dueLabel(r.due_on).text
  let state: ReminderItem['state'] = 'later'
  if (r.status === 'pending') {
    const diff = daysBetween(today(), r.due_on)
    if (diff < 0) state = 'overdue'
    if (diff === 0) state = 'today'
  } else {
    // 日期块只有月和日，历史记录跨年时要靠这里分清是哪一年
    const year = r.due_on.slice(0, 4)
    dueText = r.status === 'done' ? '已完成' : '已取消'
    if (year !== String(new Date().getFullYear())) dueText += ` · ${year}年`
  }
  return {
    id: r.id,
    petId: r.pet_id,
    petName: r.pet_name,
    type: r.type,
    icon: typeIcon(r.type),
    title: r.title,
    status: r.status,
    dueText,
    state,
    month: block.month,
    day: block.day,
    doneRecordId: r.done_record_id || 0,
  }
}

/** 完成提醒 = 去记一笔同类型的记录，保存时会把这条提醒一起标记为完成 */
export function completeReminder(r: ReminderItem): void {
  const title = encodeURIComponent(r.title)
  wx.navigateTo({ url: `/pages/record-edit/index?petId=${r.petId}&type=${r.type}&title=${title}&reminderId=${r.id}` })
}

/** 取消一条待办提醒。返回 true 表示取消成功，调用方需要刷新列表。 */
export async function cancelReminder(r: ReminderItem): Promise<boolean> {
  try {
    // 明确区分「保留提醒」和「取消提醒」，避免弹窗里两个按钮都叫「取消」。
    if (!(await confirm(`取消「${r.petName}：${r.title}」这条提醒吗？`, '取消提醒', true, '保留提醒'))) return false
    await api.cancelReminder(r.id)
    showSuccess('已取消')
    return true
  } catch (err) {
    if (!isCancel(err)) showError(err)
    return false
  }
}

/**
 * 点一条待办提醒：弹出「完成（记一笔）/ 改日期 / 取消提醒」。
 * 返回 true 表示提醒被取消了，调用方要刷新列表；另外两项会打开别的页面，回来时页面的 onShow 会刷新。
 */
export async function openReminderActions(r: ReminderItem): Promise<boolean> {
  try {
    const { tapIndex } = await wx.showActionSheet({ itemList: ['完成（记一笔）', '改日期', '取消提醒'] })
    if (tapIndex === 0) {
      completeReminder(r)
    } else if (tapIndex === 1) {
      wx.navigateTo({ url: `/pages/reminder-edit/index?id=${r.id}` })
    } else if (tapIndex === 2) {
      return cancelReminder(r)
    }
  } catch (err) {
    // 用户点了操作菜单外面、关掉了菜单，也会走到这里，这种情况不提示
    if (!isCancel(err)) showError(err)
  }
  return false
}
