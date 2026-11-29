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

/** 花费卡片里的一行：一种类型这一年花了多少 */
export interface CostRow {
  type: RecordType
  label: string
  icon: string
  /** '¥150' */
  amountText: string
  /** '2 笔' */
  countText: string
  /** 占这一年总花费的百分比（2-100），决定比例条的长度；太小的也留一点，免得看不见 */
  percent: number
}

/** 花费卡片 */
export interface CostView {
  year: number
  /** '¥450' */
  totalText: string
  /** '共 3 笔' */
  countText: string
  rows: CostRow[]
  /** 可以切换的年份：有花费记录的年份再加上今年，最近的在前 */
  years: number[]
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  petId: number
  /** 还没加载出来时是 null */
  pet: Pet | null
  /** 头像能直接显示的地址：自己服务器上的图片已经下载成本地文件；没有头像时是空字符串 */
  avatarSrc: string
  /** 按猫咪 ID 稳定分配的标题颜色 */
  titleColor: string
  genderText: string
  ageText: string
  weightText: string
  birthdayText: string
  weights: WeightPoint[]
  upcoming: UpcomingItem[]
  /** 还没加载出来时是 null */
  cost: CostView | null
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __load(): Promise<void>
  __onUpcomingTap(e: TapEvent<{ type: RecordType }>): void
  __onCostYearTap(): Promise<void>
  __onViewReminders(): void
  __onAddRecord(): void
  __onViewRecords(): void
  __onEdit(): void
  __onToggleArchive(): Promise<void>
}
