import { InviteStatus } from '../../types/api'

export interface PageData extends WechatMiniprogram.Page.DataOption {
  token: string
  loaded: boolean
  /** 邀请不存在时是 invalid */
  status: InviteStatus | 'invalid'
  householdName: string
  inviterName: string
  message: string
  joining: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __load(): Promise<void>
  __onJoin(): Promise<void>
  __onGoHome(): void
}
