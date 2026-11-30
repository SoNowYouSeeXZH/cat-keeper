import { ReminderStatus } from '../../types/api'
import { TapEvent } from '../../types/events'
import { ReminderItem } from '../../utils/reminder'

export interface PageData extends WechatMiniprogram.Page.DataOption {
  loaded: boolean
  /** 正在看哪种状态的提醒 */
  status: ReminderStatus
  statusTabs: { value: ReminderStatus; label: string }[]
  /** 按猫筛选，0 表示全部的猫 */
  petId: number
  /** 「全部」加上没归档的猫；只有一只猫时为空，不显示筛选条 */
  petFilters: { id: number; name: string }[]
  items: ReminderItem[]
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __loadSeq: number
  __load(): Promise<void>
  __onStatusTap(e: TapEvent<{ value: ReminderStatus }>): void
  __onPetTap(e: TapEvent<{ id: number }>): void
  __onItemTap(e: TapEvent<{ id: number }>): Promise<void>
  __onCancel(e: TapEvent<{ id: number }>): Promise<void>
  __onAdd(): void
}
