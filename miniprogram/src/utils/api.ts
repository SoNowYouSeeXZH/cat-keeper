import {
  CostSummary,
  HealthRecord,
  HouseholdDetail,
  Invite,
  InvitePreview,
  ListResult,
  Me,
  MessagePage,
  Pet,
  PetInput,
  PetStats,
  RecordInput,
  RecordPage,
  RecordType,
  Reminder,
  ReminderInput,
  ReminderStatus,
  SubscriptionStatus,
  WeightPoint,
} from '../types/api'
import { query, request } from './request'

/**
 * 所有后端接口。页面里只调用这里的函数，不直接拼 URL。
 * 列表接口后端返回 { items: [...] }，这里直接取出 items，页面用起来更方便。
 */
export const api = {
  // ---------- 我和家庭 ----------
  me: () => request<Me>('GET', '/me'),
  updateMe: (displayName: string) => request<Me>('PUT', '/me', { display_name: displayName }),
  /** 注销账号，立即删除，不能恢复 */
  deleteMe: () => request<void>('DELETE', '/me'),
  household: () => request<HouseholdDetail>('GET', '/household'),
  /** 只有主人能改 */
  renameHousehold: (name: string) => request<HouseholdDetail>('PUT', '/household', { name }),
  createInvite: () => request<Invite>('POST', '/household/invites'),
  previewInvite: (token: string) =>
    request<InvitePreview>('GET', `/household/invites/${encodeURIComponent(token)}`),
  joinHousehold: (token: string) => request<Me>('POST', '/household/join', { token }),
  /** 主人移除家人；传自己的 id 表示退出家庭 */
  removeMember: (userId: number) => request<void>('DELETE', `/household/members/${userId}`),

  // ---------- 猫咪 ----------
  listPets: (archived = false) =>
    request<ListResult<Pet>>('GET', `/pets${query({ archived: archived ? 1 : undefined })}`).then((r) => r.items),
  getPet: (id: number) => request<Pet>('GET', `/pets/${id}`),
  createPet: (input: PetInput) => request<Pet>('POST', '/pets', input),
  updatePet: (id: number, input: PetInput) => request<Pet>('PUT', `/pets/${id}`, input),
  archivePet: (id: number) => request<Pet>('POST', `/pets/${id}/archive`),
  unarchivePet: (id: number) => request<Pet>('POST', `/pets/${id}/unarchive`),

  // ---------- 健康记录 ----------
  listRecords: (petId: number, opts: { type?: RecordType; cursor?: string; limit?: number }) =>
    request<RecordPage>('GET', `/pets/${petId}/records${query(opts)}`),
  getRecord: (id: number) => request<HealthRecord>('GET', `/records/${id}`),
  createRecord: (petId: number, input: RecordInput) => request<HealthRecord>('POST', `/pets/${petId}/records`, input),
  updateRecord: (id: number, input: RecordInput) => request<HealthRecord>('PUT', `/records/${id}`, input),
  deleteRecord: (id: number) => request<void>('DELETE', `/records/${id}`),
  weights: (petId: number, days = 365) =>
    request<ListResult<WeightPoint>>('GET', `/pets/${petId}/weights${query({ days })}`).then((r) => r.items),
  /** 一只猫一年的花费，按类型汇总；不传 year 表示今年 */
  costs: (petId: number, year?: number) => request<CostSummary>('GET', `/pets/${petId}/costs${query({ year })}`),
  /** 首页「小发现」用的统计：记了几笔、谁记得最多、最近一次就诊、今年的花费 */
  stats: (petId: number) => request<PetStats>('GET', `/pets/${petId}/stats`),
  /** 家里记过的医院，最近去过的在前 */
  hospitals: () => request<ListResult<string>>('GET', '/hospitals').then((r) => r.items),

  // ---------- 提醒 ----------
  listReminders: (opts: { status?: ReminderStatus; until?: string }) =>
    request<ListResult<Reminder>>('GET', `/reminders${query(opts)}`).then((r) => r.items),
  createReminder: (input: ReminderInput) => request<Reminder>('POST', '/reminders', input),
  getReminder: (id: number) => request<Reminder>('GET', `/reminders/${id}`),
  /** 只改传了的字段 */
  updateReminder: (id: number, patch: { title?: string; due_on?: string }) =>
    request<Reminder>('PUT', `/reminders/${id}`, patch),
  doneReminder: (id: number, recordId?: number) =>
    request<Reminder>('POST', `/reminders/${id}/done`, recordId ? { record_id: recordId } : undefined),
  cancelReminder: (id: number) => request<Reminder>('POST', `/reminders/${id}/cancel`),

  // ---------- 订阅消息 ----------
  subscription: () => request<SubscriptionStatus>('GET', '/subscriptions'),
  acceptSubscription: (templateId: string) =>
    request<{ remaining: number }>('POST', '/subscriptions', { template_id: templateId }),

  // ---------- 站内消息 ----------
  listMessages: (opts: { cursor?: string; limit?: number }) => request<MessagePage>('GET', `/messages${query(opts)}`),
  unreadMessages: () => request<{ count: number }>('GET', '/messages/unread').then((r) => r.count),
  /** 把我的消息全部标记为已读 */
  readMessages: () => request<void>('POST', '/messages/read'),
}
