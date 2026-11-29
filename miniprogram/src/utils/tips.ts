/**
 * 首页「小发现」：根据猫的资料、体重和统计拼出几句有意思的话，首页一次显示一条，点一下换下一条。
 * 这里只做计算和拼字，不调用 wx 接口，所以能在 Node 里直接跑单元测试（tests/utils.test.ts）。
 * 参数里的 day 是「今天」的日期，由调用方传进来，测试时可以固定成某一天。
 */
import { Pet, PetStats, WeightPoint } from '../types/api'
import { addDays, ageMonths, daysBetween, formatDate } from './date'
import { centsToYuan } from './format'

// 体重趋势只看最近 90 天里的称重：太久以前的变化，说明不了现在
const WEIGHT_WINDOW_DAYS = 90
// 第一次和最后一次称重至少隔 7 天才算趋势：隔得太近，秤的误差比体重的变化还大
const WEIGHT_MIN_DAYS = 7
// 前后差不到 50 克算「没变」：家用秤本身就有几十克的误差
const WEIGHT_STABLE_GRAMS = 50
// 今年过了 30 天才说「平均每天花多少」：年初几天打一针疫苗，平均下来每天上百块，看着吓人
const COST_MIN_DAYS = 30

/**
 * 猫的月龄 → 相当于人类几岁，数据来自 International Cat Care 的对照表（icatcare.org）：
 * 1 岁相当于人类 15 岁，2 岁相当于 24 岁，之后每过一年约等于人类 4 岁。
 * 表里只列到 2 岁（24 个月），两个月龄之间的按比例估算
 */
const HUMAN_AGE: [number, number][] = [
  [0, 0], [1, 1], [2, 2], [3, 4], [4, 6], [5, 8], [6, 10],
  [7, 12], [12, 15], [18, 21], [24, 24],
]

/** 月龄换算成人类的岁数，向下取整 */
export function humanAge(months: number): number {
  // 2 岁以后每 12 个月算 4 岁，也就是每 3 个月 1 岁
  if (months >= 24) return 24 + Math.floor((months - 24) / 3)
  for (let i = 1; i < HUMAN_AGE.length; i++) {
    const [m1, y1] = HUMAN_AGE[i]
    if (months <= m1) {
      const [m0, y0] = HUMAN_AGE[i - 1]
      return Math.floor(y0 + ((months - m0) * (y1 - y0)) / (m1 - m0))
    }
  }
  return 0 // 走不到这里：24 个月以上在开头就返回了
}

/** 就诊：多久没看过病了。一次就诊记录都没有时，夸它一句 */
export function visitTip(name: string, lastVisitOn: string | null, day: string): string {
  if (!lastVisitOn) return `${name}还没有就诊记录，很健康哦`
  // 记录日期允许填到明天（容忍手机时区不对），算出负数时当作今天
  const days = Math.max(0, daysBetween(lastVisitOn, day))
  if (days === 0) return `${name}今天看过病，这几天多留意它的状态`
  if (days < 7) return `${name} ${days} 天前看过病，这几天多留意它的状态`
  return `${name}已经 ${days} 天没看过病了，继续保持`
}

/** 体重：最近 90 天里，从第一次到最后一次称重，平均每天长胖或者瘦了多少克。称重次数不够时不说 */
export function weightTip(name: string, weights: WeightPoint[], day: string): string | null {
  // weights 是接口按日期从早到晚排好的。'YYYY-MM-DD' 格式的字符串按字典序比较，就是按日期先后比较
  const since = addDays(day, -WEIGHT_WINDOW_DAYS)
  const recent = weights.filter((w) => w.date >= since)
  if (recent.length < 2) return null
  const first = recent[0]
  const last = recent[recent.length - 1]
  const days = daysBetween(first.date, last.date)
  if (days < WEIGHT_MIN_DAYS) return null

  const range = `${formatDate(first.date)}到${formatDate(last.date)}`
  const diff = last.grams - first.grams
  if (Math.abs(diff) < WEIGHT_STABLE_GRAMS) return `${range}，${name}的体重稳稳的，几乎没变`
  // 保留一位小数，String 会去掉末尾的 .0：3.25 → '3.3'，3 → '3'
  const perDay = String(Math.round((Math.abs(diff) / days) * 10) / 10)
  return diff > 0 ? `${range}，${name}平均每天长胖 ${perDay} 克` : `${range}，${name}平均每天瘦 ${perDay} 克`
}

/** 年龄：今天多少天大了，相当于人类几岁。没填生日，或者生日填在今天及以后时不说 */
export function ageTip(name: string, birthday: string | null, day: string): string | null {
  if (!birthday) return null
  const days = daysBetween(birthday, day)
  if (days <= 0) return null
  const human = humanAge(ageMonths(birthday, day))
  // 不满 1 个月时换算出来是 0 岁，后半句就不说了
  return human > 0 ? `${name}今天 ${days} 天大了，相当于人类 ${human} 岁` : `${name}今天 ${days} 天大了`
}

/** 家人：一共记了几笔、谁记得最多。自己说成「你」；没设称呼的家人不点名 */
export function familyTip(name: string, stats: PetStats): string | null {
  const n = stats.record_count
  if (n === 0) return null
  const top = stats.top_recorder
  const who = top ? (top.is_me ? '你' : top.display_name) : ''
  if (stats.recorder_count === 1) {
    return who ? `${who}已经给${name}记了 ${n} 笔，是个称职的铲屎官` : `家里已经给${name}记了 ${n} 笔`
  }
  return who ? `全家一起给${name}记了 ${n} 笔，${who}记得最多` : `全家一起给${name}记了 ${n} 笔`
}

/** 花费：今年一共花了多少、平均每天多少。今年还没记过花费时不说 */
export function costTip(name: string, yearCents: number, day: string): string | null {
  if (yearCents === 0) return null
  const total = `¥${centsToYuan(yearCents)}`
  // 今天是今年的第几天：1 月 1 日是第 1 天
  const dayOfYear = daysBetween(`${day.slice(0, 4)}-01-01`, day) + 1
  if (dayOfYear < COST_MIN_DAYS) return `今年已经在${name}身上花了 ${total}`
  const perDayCents = yearCents / dayOfYear
  if (perDayCents < 10) return `今年在${name}身上花了 ${total}，平均每天不到 1 毛钱`
  // 换成元，保留一位小数（到角）
  return `今年在${name}身上花了 ${total}，平均每天 ¥${Math.round(perDayCents / 10) / 10}`
}

/** 首页「小发现」的全部句子，顺序固定。stats 没查到（接口出错）时，只说体重和年龄 */
export function buildTips(pet: Pet, weights: WeightPoint[], stats: PetStats | null, day: string): string[] {
  const tips = [
    stats ? visitTip(pet.name, stats.last_visit_on, day) : null,
    weightTip(pet.name, weights, day),
    ageTip(pet.name, pet.birthday, day),
    stats ? familyTip(pet.name, stats) : null,
    stats ? costTip(pet.name, stats.year_cost_cents, day) : null,
  ]
  // (t): t is string 是 TypeScript 的「类型谓词」：告诉编译器过滤之后数组里只剩字符串
  return tips.filter((t): t is string => t !== null)
}

/** 今天先显示第几条：按日期轮换，同一天里每次打开都是同一条，第二天轮到下一条 */
export function dailyTipIndex(day: string, count: number): number {
  return count > 0 ? daysBetween('2000-01-01', day) % count : 0
}
