/**
 * utils/date.ts 和 utils/format.ts 的单元测试。这两个文件不调用 wx 接口，可以直接在 Node 里跑。
 * 运行：npm test（先用 tsc 编译到 .test-dist/，再用 Node 自带的测试框架 node:test 执行）
 */
import * as assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { addDays, addMonths, addYears, ageLabel, daysBetween, dueLabel, nextBirthday, timeLabel, today } from '../src/utils/date'
import { centsToYuan, defaultNextDue, gramsToKg, kgToGrams, yuanToCents } from '../src/utils/format'

describe('addMonths', () => {
  it('目标月份没有这一天时取月末', () => {
    assert.equal(addMonths('2026-01-31', 1), '2026-02-28')
    assert.equal(addMonths('2028-01-31', 1), '2028-02-29') // 闰年
    assert.equal(addMonths('2026-11-30', 3), '2027-02-28')
    assert.equal(addMonths('2026-03-31', 1), '2026-04-30')
  })

  it('普通日期和跨年', () => {
    assert.equal(addMonths('2026-05-15', 3), '2026-08-15')
    assert.equal(addMonths('2026-12-31', 1), '2027-01-31')
    assert.equal(addMonths('2026-02-28', -1), '2026-01-28')
  })
})

describe('addYears / addDays / daysBetween', () => {
  it('闰年 2 月 29 日加一年是 2 月 28 日', () => {
    assert.equal(addYears('2028-02-29', 1), '2029-02-28')
    assert.equal(addYears('2026-11-27', 1), '2027-11-27')
  })

  it('加减天数会跨月、跨年', () => {
    assert.equal(addDays('2026-12-31', 1), '2027-01-01')
    assert.equal(addDays('2026-03-01', -1), '2026-02-28')
    assert.equal(addDays('2028-03-01', -1), '2028-02-29')
  })

  it('两个日期相差几天，可以是负数', () => {
    assert.equal(daysBetween('2026-11-27', '2026-12-01'), 4)
    assert.equal(daysBetween('2026-12-01', '2026-11-27'), -4)
    assert.equal(daysBetween('2026-12-31', '2027-01-01'), 1)
  })
})

describe('dueLabel', () => {
  const t = today()
  it('今天、明天、几天后、逾期', () => {
    assert.deepEqual(dueLabel(t), { text: '今天', overdue: false })
    assert.deepEqual(dueLabel(addDays(t, 1)), { text: '明天', overdue: false })
    assert.deepEqual(dueLabel(addDays(t, 5)), { text: '5 天后', overdue: false })
    assert.deepEqual(dueLabel(addDays(t, -2)), { text: '逾期 2 天', overdue: true })
  })
})

describe('ageLabel', () => {
  const t = today()
  it('按满月计算', () => {
    assert.equal(ageLabel(t), '不到1个月')
    assert.equal(ageLabel(addMonths(t, -5)), '5个月')
    assert.equal(ageLabel(addMonths(t, -24)), '2岁')
    assert.equal(ageLabel(addMonths(t, -27)), '2岁3个月')
  })
})

describe('nextBirthday', () => {
  it('今年的生日还没到、正好是今天、已经过了', () => {
    assert.deepEqual(nextBirthday('2023-12-01', '2026-11-28'), { days: 3, age: 3 })
    assert.deepEqual(nextBirthday('2023-11-28', '2026-11-28'), { days: 0, age: 3 })
    assert.deepEqual(nextBirthday('2023-05-01', '2026-11-28'), { days: 154, age: 4 })
  })

  it('还不满 1 岁时，看的是 1 岁生日', () => {
    assert.deepEqual(nextBirthday('2026-03-01', '2026-11-28'), { days: 93, age: 1 })
    assert.deepEqual(nextBirthday('2026-11-28', '2026-11-28'), { days: 365, age: 1 }) // 今天刚出生
  })

  it('2 月 29 日出生的，平年按 2 月 28 日过；生日填在未来时返回 null', () => {
    assert.deepEqual(nextBirthday('2024-02-29', '2026-02-27'), { days: 1, age: 2 })
    assert.deepEqual(nextBirthday('2024-02-29', '2028-02-29'), { days: 0, age: 4 })
    assert.equal(nextBirthday('2026-12-01', '2026-11-28'), null)
  })
})

describe('timeLabel', () => {
  // 都用本地时间构造，测试在哪个时区跑结果都一样
  const now = new Date(2026, 10, 27, 15, 0)
  const iso = (y: number, m: number, d: number, h: number, min: number) => new Date(y, m - 1, d, h, min).toISOString()
  it('今天只显示时间，昨天带「昨天」，更早的显示日期，往年的带年份', () => {
    assert.equal(timeLabel(iso(2026, 11, 27, 9, 5), now), '09:05')
    assert.equal(timeLabel(iso(2026, 11, 26, 20, 30), now), '昨天 20:30')
    assert.equal(timeLabel(iso(2026, 11, 20, 9, 0), now), '11月20日')
    assert.equal(timeLabel(iso(2025, 12, 31, 9, 0), now), '2025年12月31日')
  })
})

describe('defaultNextDue', () => {
  it('疫苗 1 年、体内驱虫 3 个月、体外驱虫 1 个月，其他类型没有默认日期', () => {
    assert.equal(defaultNextDue('vaccine', '2026-11-27'), '2027-11-27')
    assert.equal(defaultNextDue('deworm_internal', '2026-11-30'), '2027-02-28')
    assert.equal(defaultNextDue('deworm_external', '2026-01-31'), '2026-02-28')
    assert.equal(defaultNextDue('weight', '2026-11-27'), null)
    assert.equal(defaultNextDue('checkup', '2026-11-27'), null)
  })
})

describe('体重、花费的单位换算', () => {
  it('公斤 → 克：小数不会因为浮点误差差一克', () => {
    assert.equal(kgToGrams('4.85'), 4850)
    assert.equal(kgToGrams(' 4.2 '), 4200)
    assert.equal(kgToGrams('0.1'), 100)
    assert.equal(kgToGrams(''), null)
    assert.ok(Number.isNaN(kgToGrams('abc')))
    assert.ok(Number.isNaN(kgToGrams('-1')), '负数不是合法体重')
  })

  it('元 → 分', () => {
    assert.equal(yuanToCents('120.5'), 12050)
    assert.equal(yuanToCents('0.1'), 10)
    assert.equal(yuanToCents('19.99'), 1999)
    assert.equal(yuanToCents(''), null)
    assert.ok(Number.isNaN(yuanToCents('-5')))
    assert.ok(Number.isNaN(yuanToCents('十块')))
  })

  it('显示：去掉末尾多余的 0，没填时是空字符串', () => {
    assert.equal(gramsToKg(4850), '4.85')
    assert.equal(gramsToKg(5000), '5')
    assert.equal(gramsToKg(null), '')
    assert.equal(centsToYuan(12050), '120.5')
    assert.equal(centsToYuan(null), '')
  })
})
