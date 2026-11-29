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
  /** 页面上显示的照片：自己服务器上的已经下载成本地文件，顺序和 record.photos 一样 */
  photoSrcs: string[]
  /** 照片上方显示「点一下放大，长按可以保存到手机」，用户长按过一次照片后不再显示 */
  photoHint: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __load(): Promise<void>
  __onPreview(e: TapEvent<{ index: number }>): void
  __onPhotoLongPress(e: TapEvent<{ index: number }>): Promise<void>
  __onEdit(): void
  __onDelete(): Promise<void>
}
