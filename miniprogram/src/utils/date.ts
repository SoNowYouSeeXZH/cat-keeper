/**
 * 日期工具。日期一律用 'YYYY-MM-DD' 字符串，和后端一致。
 * 这里只做「日历日期」的计算，不涉及时分秒和时区。
 */

function pad(n: number): string {
  return n < 10 ? `0${n}` : `${n}`
}

/** Date → 'YYYY-MM-DD'（按手机本地时间） */
export function toDateString(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** 今天 */
export function today(): string {
  return toDateString(new Date())
}

function parts(s: string): [number, number, number] {
  const [y, m, d] = s.split('-').map(Number)
  return [y, m, d]
}

/** 'YYYY-MM-DD' → 当天中午 12 点的 Date。用中午而不是 0 点，避免跨时区或夏令时把日期算偏一天 */
function toDate(s: string): Date {
  const [y, m, d] = parts(s)
  return new Date(y, m - 1, d, 12)
}

/** n 天后（n 为负数时是 n 天前） */
export function addDays(s: string, n: number): string {
  const d = toDate(s)
  d.setDate(d.getDate() + n)
  return toDateString(d)
}

/**
 * n 个月后。目标月份没有这一天时取月末：1 月 31 日 + 1 个月 = 2 月 28 日（闰年 29 日）。
 * 直接用 Date.setMonth 的话会进位成 3 月 3 日，驱虫提醒就会晚好几天。
 */
export function addMonths(s: string, n: number): string {
  const [y, m, d] = parts(s)
  const target = new Date(y, m - 1 + n, 1, 12)
  // 下个月的第 0 天 = 这个月的最后一天
  const lastDay = new Date(target.getFullYear(), target.getMonth() + 1, 0).getDate()
  target.setDate(Math.min(d, lastDay))
  return toDateString(target)
}

/** n 年后（2 月 29 日加一年取 2 月 28 日） */
export function addYears(s: string, n: number): string {
  return addMonths(s, n * 12)
}

/** b 比 a 晚几天，可以是负数 */
export function daysBetween(a: string, b: string): number {
  return Math.round((toDate(b).getTime() - toDate(a).getTime()) / 86400000)
}

/** '2026-11-26' → '11月26日'；不是今年时带上年份 */
export function formatDate(s: string): string {
  const [y, m, d] = parts(s)
  return y === new Date().getFullYear() ? `${m}月${d}日` : `${y}年${m}月${d}日`
}

/** 提醒的相对时间：今天、明天、3 天后、逾期 2 天 */
export function dueLabel(due: string): { text: string; overdue: boolean } {
  const diff = daysBetween(today(), due)
  if (diff === 0) return { text: '今天', overdue: false }
  if (diff === 1) return { text: '明天', overdue: false }
  if (diff > 1) return { text: `${diff} 天后`, overdue: false }
  return { text: `逾期 ${-diff} 天`, overdue: true }
}

/** 从 birthday 到 on 这天满了几个月：这个月的生日还没到，这个月就不算 */
export function ageMonths(birthday: string, on: string): number {
  const [by, bm, bd] = parts(birthday)
  const [ty, tm, td] = parts(on)
  let months = (ty - by) * 12 + (tm - bm)
  if (td < bd) months -= 1 // 这个月的生日还没到
  return months
}

/** 年龄：'2岁3个月'、'5个月'、'不到1个月' */
export function ageLabel(birthday: string): string {
  const months = ageMonths(birthday, today())
  if (months < 1) return '不到1个月'
  const years = Math.floor(months / 12)
  const rest = months % 12
  if (years === 0) return `${rest}个月`
  return rest === 0 ? `${years}岁` : `${years}岁${rest}个月`
}

/**
 * 从 from 这天算起，下一次过生日还有几天（当天就是生日时为 0）、过的是几岁。
 * 2 月 29 日出生的，不是闰年时按 2 月 28 日过（和 addYears 的规则一样）。
 * 生日填在 from 之后（数据有误）时返回 null。
 */
export function nextBirthday(birthday: string, from: string): { days: number; age: number } | null {
  if (daysBetween(birthday, from) < 0) return null
  let age = parts(from)[0] - parts(birthday)[0]
  // 今年的生日已经过了，或者是今年才出生的（还没满 1 岁），就看明年那一次
  if (age < 1 || daysBetween(from, addYears(birthday, age)) < 0) age += 1
  return { days: daysBetween(from, addYears(birthday, age)), age }
}

/** '2026-11-26' → '2026年11月'，记录时间线按月分组用 */
export function monthLabel(s: string): string {
  const [y, m] = parts(s)
  return `${y}年${m}月`
}

/** '2026-11-26' → { month: '11月', day: '26' }，提醒左侧的日期块用 */
export function dateBlock(s: string): { month: string; day: string } {
  const [, m, d] = parts(s) // 解构时用逗号跳过不要的年份
  return { month: `${m}月`, day: String(d) }
}

/**
 * 消息的时间（接口给的是 UTC 的 ISO 时间，new Date 会换成手机本地时间）：
 * 今天显示「09:05」，昨天「昨天 09:05」，今年更早的「11月20日」，往年的带上年份。
 */
export function timeLabel(iso: string, now: Date = new Date()): string {
  const d = new Date(iso)
  const day = toDateString(d)
  const todayStr = toDateString(now)
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  if (day === todayStr) return hm
  if (day === addDays(todayStr, -1)) return `昨天 ${hm}`
  const md = `${d.getMonth() + 1}月${d.getDate()}日`
  return d.getFullYear() === now.getFullYear() ? md : `${d.getFullYear()}年${md}`
}

/** 按当前时间问好 */
export function greeting(now: Date = new Date()): string {
  const h = now.getHours()
  if (h < 5) return '夜深了'
  if (h < 11) return '早上好'
  if (h < 13) return '中午好'
  if (h < 18) return '下午好'
  return '晚上好'
}
