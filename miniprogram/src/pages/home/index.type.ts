import { RecordType } from '../../types/api'
import { ComponentEvent, TapEvent } from '../../types/events'
import { ReminderItem } from '../../utils/reminder'

export interface PetChip {
  id: number
  name: string
  /** 照片的 fileID；为空时显示默认的猫头图片 */
  avatar: string
}

/** 首页主卡上展示的当前这只猫 */
export interface CurrentPet {
  id: number
  name: string
  avatar: string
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
  /** 第一次登录、还没设称呼时，弹窗请用户设一个 */
  profilePrompt: boolean
  myUserId: number
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __load(): Promise<void>
  __onProfileSave(e: ComponentEvent<{ name: string }>): Promise<void>
  __onProfileSkip(): void
  __onPetTap(e: TapEvent<{ id: number }>): void
  __onBirthdayTap(e: TapEvent<{ id: number }>): void
  __onOpenPet(): void
  __onAddPet(): void
  __onQuickAdd(e: TapEvent<{ type: RecordType }>): void
  __onReminderTap(e: TapEvent<{ id: number }>): Promise<void>
  __onTodayTap(e: TapEvent<{ id: number }>): Promise<void>
  __onTodayDone(e: TapEvent<{ id: number }>): void
  __onAddReminder(): void
  __onViewAllReminders(): void
  __onRecentTap(e: TapEvent<{ id: number }>): void
  __onViewAllRecords(): void
}
