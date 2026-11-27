import { Gender, RecordType } from '../types/api'
import { addMonths, addYears } from './date'

export interface TypeOption {
  value: RecordType
  label: string
  /**
   * 图标图片的路径（以 / 开头表示从小程序根目录 src/ 算起）。图片来自 Microsoft Fluent Emoji 3D，MIT 许可。
   * 颜色不放在这里：wxml 用 type-icon--{{type}} 这样的 class 给图标加彩色圆底，颜色在 app.scss 里
   */
  icon: string
}

/** 记录类型，按常用程度排序 */
export const RECORD_TYPES: TypeOption[] = [
  { value: 'deworm_internal', label: '体内驱虫', icon: '/assets/emoji/pill.png' },
  { value: 'deworm_external', label: '体外驱虫', icon: '/assets/emoji/shield.png' },
  { value: 'vaccine', label: '疫苗', icon: '/assets/emoji/syringe.png' },
  { value: 'weight', label: '称重', icon: '/assets/emoji/scale.png' },
  { value: 'checkup', label: '体检', icon: '/assets/emoji/stethoscope.png' },
  { value: 'visit', label: '就诊', icon: '/assets/emoji/hospital.png' },
  { value: 'other', label: '其他', icon: '/assets/emoji/memo.png' },
]

export function typeLabel(type: string): string {
  const found = RECORD_TYPES.find((t) => t.value === type)
  return found ? found.label : '其他'
}

/** 类型图标的图片路径 */
export function typeIcon(type: string): string {
  const found = RECORD_TYPES.find((t) => t.value === type)
  return found ? found.icon : '/assets/emoji/memo.png'
}

/**
 * 疫苗和驱虫的默认下次日期：疫苗 1 年，体内驱虫 3 个月，体外驱虫 1 个月。
 * 其他类型没有固定周期，返回 null。
 */
export function defaultNextDue(type: RecordType, from: string): string | null {
  switch (type) {
    case 'vaccine':
      return addYears(from, 1)
    case 'deworm_internal':
      return addMonths(from, 3)
    case 'deworm_external':
      return addMonths(from, 1)
    default:
      return null
  }
}

export const GENDERS: { value: Gender; label: string }[] = [
  { value: 'male', label: '弟弟' },
  { value: 'female', label: '妹妹' },
  { value: 'unknown', label: '不确定' },
]

export function genderLabel(g: Gender): string {
  const found = GENDERS.find((x) => x.value === g)
  return found ? found.label : '不确定'
}

/** 4850 克 → '4.85'（公斤，去掉末尾多余的 0） */
export function gramsToKg(grams: number | null): string {
  return grams === null ? '' : String(grams / 1000)
}

/**
 * 输入框里的公斤数 → 克。空字符串返回 null（没填）；不是数字或者是负数返回 NaN，调用方用 Number.isNaN 判断。
 * 用 Math.round：0.1 + 0.2 这类小数在计算机里不精确，直接乘 1000 可能得到 4849.999…
 */
export function kgToGrams(text: string): number | null {
  const s = text.trim()
  if (s === '') return null
  const kg = Number(s)
  return Number.isFinite(kg) && kg >= 0 ? Math.round(kg * 1000) : NaN
}

/** 12050 分 → '120.5'（元） */
export function centsToYuan(cents: number | null): string {
  return cents === null ? '' : String(cents / 100)
}

/** 输入框里的元 → 分。规则同 kgToGrams */
export function yuanToCents(text: string): number | null {
  const s = text.trim()
  if (s === '') return null
  const yuan = Number(s)
  return Number.isFinite(yuan) && yuan >= 0 ? Math.round(yuan * 100) : NaN
}
