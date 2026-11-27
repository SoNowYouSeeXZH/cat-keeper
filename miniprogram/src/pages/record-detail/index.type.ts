import { HealthRecord } from '../../types/api'
import { TapEvent } from '../../types/events'

export interface PageData extends WechatMiniprogram.Page.DataOption {
  recordId: number
  record: HealthRecord | null
  petName: string
  typeLabel: string
  icon: string
  title: string
  dateText: string
  weightText: string
  costText: string
  deleting: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __load(): Promise<void>
  __onPreview(e: TapEvent<{ index: number }>): void
  __onEdit(): void
  __onDelete(): Promise<void>
}
