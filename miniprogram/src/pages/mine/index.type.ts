import { SubscriptionStatus } from '../../types/api'
import { ComponentEvent, TapEvent } from '../../types/events'

export interface MemberItem {
  userId: number
  name: string
  /** 名字的第一个字，显示在圆圈里 */
  initial: string
  roleText: string
  isMe: boolean
  /** 点这一行能做什么：主人点别人是「移除」，家人点自己是「退出」，其他情况不能操作 */
  action: '' | 'remove' | 'leave'
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  loading: boolean
  loadError: string
  loaded: boolean
  householdName: string
  myUserId: number
  myName: string
  isOwner: boolean
  members: MemberItem[]
  archivedPets: { id: number; name: string }[]
  /** 未读消息数 */
  unread: number
  /** 成功查过才知道是否有新消息；失败时保留旧数字，但不更新角标。 */
  unreadKnown: boolean
  unreadError: boolean
  /** 提醒推送额度；服务端没配置模板、小程序也没填模板 ID 时为 null，不显示这张卡片 */
  credit: SubscriptionStatus | null
  devMode: boolean
  /** 开发模式下用 X-Dev-OpenID 模拟身份：这时才能切换模拟用户，真实登录时每个人就是自己 */
  devMockUser: boolean
  devOpenId: string
  /** 是否显示「我的称呼」弹窗 */
  nameSheet: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  /** 防止迟到的刷新覆盖新资料 */
  __loadSeq: number
  __load(): Promise<void>
  __onRetry(): Promise<void>
  __onRenameHousehold(): Promise<void>
  __onEditName(): void
  __onNameSave(e: ComponentEvent<{ name: string }>): Promise<void>
  __onNameCancel(): void
  __onMemberTap(e: TapEvent<{ id: number }>): Promise<void>
  __onArchivedTap(e: TapEvent<{ id: number }>): void
  __onOpenMessages(): void
  __onAddCredit(): Promise<void>
  __onDeleteAccount(): Promise<void>
  __onSwitchDevUser(): Promise<void>
  __onDevCreateInvite(): Promise<void>
  __onDevOpenInvite(): Promise<void>
}
