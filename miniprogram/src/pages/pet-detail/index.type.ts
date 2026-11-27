import { Pet, RecordType, WeightPoint } from '../../types/api'
import { TapEvent } from '../../types/events'

/** 「接下来」里的一格：某种周期性的事，这只猫最近一次要做是哪天 */
export interface UpcomingItem {
  type: RecordType
  label: string
  icon: string
  /** 这种类型最早到期的待办提醒；没有时是 0 */
  reminderId: number
  /** '12月16日'；不是今年的写成 '2027-11-27'；没有提醒时是 '未设置' */
  dateText: string
  /** '20 天后'、'逾期 3 天'；没有提醒时为空 */
  dueText: string
  overdue: boolean
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  petId: number
  /** 还没加载出来时是 null */
  pet: Pet | null
  genderText: string
  ageText: string
  weightText: string
  birthdayText: string
  weights: WeightPoint[]
  upcoming: UpcomingItem[]
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __load(): Promise<void>
  __onUpcomingTap(e: TapEvent<{ type: RecordType }>): void
  __onViewReminders(): void
  __onAddRecord(): void
  __onViewRecords(): void
  __onEdit(): void
  __onToggleArchive(): Promise<void>
}
