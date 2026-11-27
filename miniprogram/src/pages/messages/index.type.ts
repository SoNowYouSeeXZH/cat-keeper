import { MessageKind, RecordType } from '../../types/api'
import { TapEvent } from '../../types/events'

/** 消息列表里的一行 */
export interface MessageItem {
  id: number
  kind: MessageKind
  type: RecordType
  icon: string
  content: string
  /** 「09:05」「昨天 09:05」「11月20日」 */
  timeText: string
  /** 打开这一页之前是未读的，左边显示小红点 */
  unread: boolean
  /** 没有时是 0 */
  reminderId: number
  /** 没有、或者记录已经删除时是 0 */
  recordId: number
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  loaded: boolean
  items: MessageItem[]
  cursor: string
  loading: boolean
  finished: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __reload(): Promise<void>
  __loadMore(): Promise<void>
  __onItemTap(e: TapEvent<{ id: number }>): void
}
