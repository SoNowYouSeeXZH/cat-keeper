import { Pet, RecordType } from '../../types/api'
import { TapEvent } from '../../types/events'

/** 时间线上的一条记录，展示用的文字都在 TS 里算好，wxml 只负责显示 */
export interface RecordItem {
  id: number
  type: RecordType
  icon: string
  title: string
  /** 所属月份，比如「2026年11月」，用来分组 */
  month: string
  /** 组内显示的日期，比如「26日」 */
  dayText: string
  /** 「4.85kg · ¥120 · 某某医院」这样的补充信息 */
  extra: string
  thumb: string
  photoCount: number
}

/** 同一个月的记录放在一组 */
export interface RecordGroup {
  month: string
  items: RecordItem[]
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  pets: Pet[]
  currentPet: Pet | null
  /** 为空字符串表示全部类型 */
  filterType: RecordType | ''
  filters: { value: RecordType | ''; label: string }[]
  groups: RecordGroup[]
  /** 已经加载的记录条数，用来判断是否显示空状态 */
  total: number
  cursor: string
  loading: boolean
  loadError: string
  /** 已经加载完所有记录 */
  finished: boolean
  /** 列表加载完成前不显示空状态，避免闪一下「还没有记录」 */
  loaded: boolean
  /** 列表上方显示「长按一条记录，可以编辑或删除」，用户长按过一次记录后不再显示 */
  recordHint: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  /** 每次重新加载加一。请求回来时序号已经变了，说明之后又开始了新的加载，这次的结果作废 */
  __seq: number
  /** 重试初始化、当前筛选，或失败的下一页，不能混用 */
  __retryMode: 'init' | 'reload' | 'more'
  __init(): Promise<void>
  __onRetry(): Promise<void>
  /** clear 为 true 时先清空列表（换了猫或筛选条件）；为 false 时后台刷新，数据回来前旧列表照常显示 */
  __reload(clear: boolean): Promise<void>
  __loadMore(): Promise<void>
  __onPetTap(e: TapEvent<{ id: number }>): void
  __onFilterTap(e: TapEvent<{ value: RecordType | '' }>): void
  __onItemTap(e: TapEvent<{ id: number }>): void
  __onItemLongPress(e: TapEvent<{ id: number }>): Promise<void>
  __onAdd(): void
  __onAddPet(): void
}
