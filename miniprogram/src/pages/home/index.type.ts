import { RecordType } from '../../types/api'
import { ComponentEvent, TapEvent } from '../../types/events'
import { ReminderItem } from '../../utils/reminder'

export interface PetChip {
  id: number
  name: string
  /** 照片的 fileID；为空时显示默认的猫头图片 */
  avatar: string
  /** 按猫咪 ID 稳定分配的标题颜色 */
  titleColor: string
}

/** 首页主卡上展示的当前这只猫 */
export interface CurrentPet {
  id: number
  name: string
  avatar: string
  /** 按猫咪 ID 稳定分配的标题颜色 */
  titleColor: string
  /** 「英短 · 弟弟」这一行 */
  subtitle: string
  weightText: string
  ageText: string
  neuteredText: string
}

export interface RecentItem {
  id: number
  type: RecordType
  icon: string
  title: string
  dateText: string
}

/** 7 天内要过生日的猫 */
export interface BirthdayItem {
  id: number
  /** 还有几天，0 是今天，用来排序 */
  days: number
  /** 「今天是福仔的 3 岁生日」 */
  text: string
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  loading: boolean
  loadError: string
  /** 只在完整加载成功后置为 true，刷新失败仍保留旧内容 */
  loaded: boolean
  greetingText: string
  summaryText: string
  pets: PetChip[]
  current: CurrentPet | null
  /** 今天到期和已经逾期的提醒，显示在顶部「今天要做」 */
  todayItems: ReminderItem[]
  /** 30 天内、今天以后到期的提醒 */
  reminders: ReminderItem[]
  recent: RecentItem[]
  quickTypes: { value: RecordType; label: string; icon: string }[]
  birthdays: BirthdayItem[]
  /** 「小发现」的全部句子（utils/tips.ts 拼好的），一次显示一条 */
  tips: string[]
  /** 现在显示的是 tips 里的第几条 */
  tipIndex: number
  /** 长按操作的提示（「长按头像，可以…」这类小字），用户长按过一次就不再显示 */
  petHint: boolean
  reminderHint: boolean
  recordHint: boolean
  /** 第一次登录、还没设称呼时，弹窗请用户设一个 */
  profilePrompt: boolean
  myUserId: number
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  /** 每次加载加一。异步请求回来时序号已经变了，说明结果已过期，不能覆盖新页面状态 */
  __loadSeq: number
  __load(): Promise<void>
  __onRetry(): Promise<void>
  __onProfileSave(e: ComponentEvent<{ name: string }>): Promise<void>
  __onProfileSkip(): void
  __onPetTap(e: TapEvent<{ id: number }>): void
  __onPetLongPress(e: TapEvent<{ id: number }>): Promise<void>
  __onReminderLongPress(e: TapEvent<{ id: number }>): Promise<void>
  __onRecentLongPress(e: TapEvent<{ id: number }>): Promise<void>
  __onBirthdayTap(e: TapEvent<{ id: number }>): void
  __onTipTap(): void
  __onOpenPet(): void
  __onAddWeight(): void
  __onEditPetField(e: TapEvent<{ field: 'birthday' | 'neutered' }>): void
  __onAddPet(): void
  __onQuickAdd(e: TapEvent<{ type: RecordType }>): void
  __onReminderTap(e: TapEvent<{ id: number }>): Promise<void>
  __onTodayTap(e: TapEvent<{ id: number }>): Promise<void>
  __onTodayDone(e: TapEvent<{ id: number }>): void
  __onReminderCancel(e: TapEvent<{ id: number }>): Promise<void>
  __onAddReminder(): void
  __onViewAllReminders(): void
  __onRecentTap(e: TapEvent<{ id: number }>): void
  __onViewAllRecords(): void
}
