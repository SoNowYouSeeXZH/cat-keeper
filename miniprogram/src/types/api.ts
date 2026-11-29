/**
 * 接口类型：和后端 server/internal/httpapi 里的 DTO 一一对应。后端改了接口格式，这里要同步改。
 * 日期字段都是 'YYYY-MM-DD' 字符串；时间字段（xxx_at）是 ISO 8601 字符串（UTC）。
 */

export type RecordType =
  | 'vaccine'
  | 'deworm_internal'
  | 'deworm_external'
  | 'checkup'
  | 'visit'
  | 'weight'
  | 'other'
export type Gender = 'male' | 'female' | 'unknown'
export type Role = 'owner' | 'member'
export type ReminderStatus = 'pending' | 'done' | 'cancelled'
export type InviteStatus = 'valid' | 'expired' | 'used' | 'joined'

/** 后端统一的错误响应 */
export interface ApiErrorBody {
  code: string
  message: string
}

/** 列表接口统一的外层结构 */
export interface ListResult<T> {
  items: T[]
}

export interface Me {
  user_id: number
  role: Role
  display_name: string
  household: { id: number; name: string }
}

/** POST /login 的响应（开发模式下的真实登录）：之后的请求都在 Authorization 头里带上 token */
export interface LoginResult {
  token: string
  me: Me
}

export interface Member {
  user_id: number
  role: Role
  display_name: string
  joined_at: string
  is_me: boolean
}

export interface HouseholdDetail {
  id: number
  name: string
  members: Member[]
}

export interface Invite {
  token: string
  expires_at: string
}

export interface InvitePreview {
  household_name: string
  inviter_name: string
  status: InviteStatus
  expires_at: string
}

export interface Pet {
  id: number
  name: string
  /** 头像：云存储的 fileID（cloud://），或者自己服务器上能直接显示的图片地址；没有头像时是空字符串 */
  avatar_file_id: string
  breed: string
  gender: Gender
  birthday: string | null
  neutered: boolean
  note: string
  archived: boolean
  created_at: string
}

export interface PetInput {
  name: string
  avatar_file_id: string
  breed: string
  gender: Gender
  birthday: string | null
  neutered: boolean
  note: string
}

/** 叫 HealthRecord 而不是 Record：Record 是 TypeScript 内置的工具类型名 */
export interface HealthRecord {
  id: number
  pet_id: number
  type: RecordType
  occurred_on: string
  title: string
  weight_grams: number | null
  cost_cents: number | null
  hospital: string
  note: string
  photos: string[]
  created_by: number
  created_at: string
}

export interface RecordInput {
  type: RecordType
  occurred_on: string
  title: string
  weight_grams: number | null
  cost_cents: number | null
  hospital: string
  note: string
  photos: string[]
  /** 只在新建时有效：顺带建一条下次提醒 */
  next_reminder?: { due_on: string; title: string }
  /** 只在新建时有效：同时把这些待办提醒标记为完成（不是这只猫的、已经完成或取消的会被跳过） */
  done_reminder_ids?: number[]
}

export interface RecordPage {
  items: HealthRecord[]
  /** 为空字符串表示没有下一页 */
  next_cursor: string
}

export interface WeightPoint {
  date: string
  grams: number
}

/** 一种记录类型一年的花费合计 */
export interface TypeCost {
  type: RecordType
  total_cents: number
  /** 有几条记录填了花费 */
  count: number
}

/** GET /pets/:id/costs：一只猫一年的花费 */
export interface CostSummary {
  year: number
  total_cents: number
  count: number
  /** 金额从高到低 */
  by_type: TypeCost[]
  /** 有花费记录的年份，最近的在前 */
  years: number[]
}

/** GET /pets/:id/stats：首页「小发现」用的几项统计 */
export interface PetStats {
  /** 一共记了几笔 */
  record_count: number
  /** 有几个人记过，包括已经离开家庭的人 */
  recorder_count: number
  /** 记得最多的人；有人并列第一、或者这个人已经不在家里时是 null */
  top_recorder: { user_id: number; display_name: string; is_me: boolean; count: number } | null
  /** 最近一次就诊的日期；没有就诊记录时是 null */
  last_visit_on: string | null
  /** 今年的花费合计（分） */
  year_cost_cents: number
}

export interface Reminder {
  id: number
  pet_id: number
  pet_name: string
  type: RecordType
  title: string
  due_on: string
  status: ReminderStatus
  source_record_id: number | null
  done_record_id: number | null
  created_at: string
}

export interface ReminderInput {
  pet_id: number
  type: RecordType
  title: string
  due_on: string
}

/** 提醒推送额度。一次性订阅：用户每允许一次，才能给他推送一条提醒 */
export interface SubscriptionStatus {
  /** 服务端配置了提醒模板。没配置时不会推送，「我的」页不显示额度 */
  enabled: boolean
  remaining: number
  /** 最多能攒几次 */
  max: number
}

/** 站内消息的种类：提醒到期、家人记了一笔、家人直接完成了提醒、家人取消了提醒 */
export type MessageKind = 'reminder_due' | 'record_created' | 'reminder_done' | 'reminder_cancelled'

export interface Message {
  id: number
  kind: MessageKind
  /** 记录或提醒的类型，按它显示图标 */
  type: RecordType
  /** 后端拼好的一句话，比如「妈妈给福仔记了一笔「体内驱虫」」 */
  content: string
  pet_id: number
  reminder_id: number | null
  /** 记录被删除后是 null */
  record_id: number | null
  read: boolean
  created_at: string
}

export interface MessagePage {
  items: Message[]
  /** 为空字符串表示没有下一页 */
  next_cursor: string
}
