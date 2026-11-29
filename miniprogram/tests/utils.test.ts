/**
 * utils/date.ts、utils/format.ts、utils/theme.ts、utils/tips.ts 的单元测试。这几个文件不调用 wx 接口，可以直接在 Node 里跑。
 * 运行：npm test（先用 tsc 编译到 .test-dist/，再用 Node 自带的测试框架 node:test 执行）
 */
import * as assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { Pet, PetStats, WeightPoint } from '../src/types/api'
import {
  addDays,
  addMonths,
  addYears,
  ageLabel,
  ageMonths,
  daysBetween,
  dueLabel,
  formatDate,
  nextBirthday,
  timeLabel,
  today,
} from '../src/utils/date'
import { centsToYuan, defaultNextDue, gramsToKg, kgToGrams, yuanToCents } from '../src/utils/format'
import { petTitleColor } from '../src/utils/theme'
import { ageTip, buildTips, costTip, dailyTipIndex, familyTip, humanAge, visitTip, weightTip } from '../src/utils/tips'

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

describe('petTitleColor', () => {
  it('同一只猫颜色稳定，前八只猫使用不同颜色', () => {
    const colors = Array.from({ length: 8 }, (_, index) => petTitleColor(index + 1))
    assert.equal(petTitleColor(3), petTitleColor(3))
    assert.equal(new Set(colors).size, colors.length)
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

  it('ageMonths：这个月的生日还没到，这个月不算', () => {
    assert.equal(ageMonths('2023-05-01', '2026-11-28'), 42)
    assert.equal(ageMonths('2026-01-31', '2026-02-28'), 0)
    assert.equal(ageMonths('2026-01-28', '2026-02-28'), 1)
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

// ---------- 首页「小发现」 ----------

/** 一只叫福仔的猫，只有生日不同 */
function pet(birthday: string | null): Pet {
  return {
    id: 1,
    name: '福仔',
    avatar_file_id: '',
    breed: '',
    gender: 'male',
    birthday,
    neutered: true,
    note: '',
    archived: false,
    created_at: '',
  }
}

/** 统计数据：没写的字段都是「什么都没有」 */
function stats(fields: Partial<PetStats>): PetStats {
  const empty: PetStats = { record_count: 0, recorder_count: 0, top_recorder: null, last_visit_on: null, year_cost_cents: 0 }
  return Object.assign(empty, fields)
}

describe('humanAge', () => {
  it('按 International Cat Care 的对照表：1 岁 15、2 岁 24，之后每年 4 岁', () => {
    assert.equal(humanAge(0), 0)
    assert.equal(humanAge(1), 1)
    assert.equal(humanAge(3), 4)
    assert.equal(humanAge(12), 15)
    assert.equal(humanAge(18), 21)
    assert.equal(humanAge(24), 24)
    assert.equal(humanAge(36), 28)
    assert.equal(humanAge(60), 36)
  })

  it('两个月龄之间按比例估算，向下取整', () => {
    assert.equal(humanAge(9), 13) // 7 个月 12 岁、12 个月 15 岁，中间 9 个月是 13.2
    assert.equal(humanAge(40), 29) // 3 岁 4 个月：28 + 1.33
  })
})

describe('visitTip', () => {
  const day = '2026-11-28'
  it('没有就诊记录、今天、几天前、很久没看过病', () => {
    assert.equal(visitTip('福仔', null, day), '福仔还没有就诊记录，很健康哦')
    assert.equal(visitTip('福仔', day, day), '福仔今天看过病，这几天多留意它的状态')
    assert.equal(visitTip('福仔', '2026-11-29', day), '福仔今天看过病，这几天多留意它的状态') // 记录填在明天
    assert.equal(visitTip('福仔', '2026-11-25', day), '福仔 3 天前看过病，这几天多留意它的状态')
    assert.equal(visitTip('福仔', '2026-07-23', day), '福仔已经 128 天没看过病了，继续保持')
  })
})

describe('weightTip', () => {
  // 日期用相对今天的写法：formatDate 对今年和往年的写法不一样，换一年跑测试结果也要对
  const t = today()
  const w = (daysAgo: number, grams: number): WeightPoint => ({ date: addDays(t, -daysAgo), grams })
  const range = (from: number, to: number) => `${formatDate(addDays(t, -from))}到${formatDate(addDays(t, -to))}`

  it('只看最近 90 天：从第一次到最后一次称重，平均每天长胖、变瘦', () => {
    // 120 天前那次不在范围里；80 天里长了 250 克，平均每天 3.125 克
    assert.equal(
      weightTip('福仔', [w(120, 4000), w(80, 4500), w(40, 4600), w(0, 4750)], t),
      `${range(80, 0)}，福仔平均每天长胖 3.1 克`,
    )
    assert.equal(weightTip('福仔', [w(60, 5000), w(0, 4700)], t), `${range(60, 0)}，福仔平均每天瘦 5 克`)
  })

  it('前后差不到 50 克算没变', () => {
    assert.equal(weightTip('福仔', [w(30, 4500), w(0, 4530)], t), `${range(30, 0)}，福仔的体重稳稳的，几乎没变`)
  })

  it('称重次数不够、两次隔得太近时不说', () => {
    assert.equal(weightTip('福仔', [], t), null)
    assert.equal(weightTip('福仔', [w(200, 4000), w(0, 4500)], t), null) // 90 天里只有一次
    assert.equal(weightTip('福仔', [w(3, 4500), w(0, 4800)], t), null) // 只隔了 3 天
  })
})

describe('ageTip', () => {
  const day = '2026-11-28'
  it('多少天大、相当于人类几岁', () => {
    assert.equal(daysBetween('2023-05-01', day), 1307)
    assert.equal(ageTip('福仔', '2023-05-01', day), '福仔今天 1307 天大了，相当于人类 30 岁') // 3 岁半
    assert.equal(ageTip('福仔', '2026-11-08', day), '福仔今天 20 天大了') // 不满 1 个月，不说人类年龄
  })

  it('没填生日、生日填在今天及以后时不说', () => {
    assert.equal(ageTip('福仔', null, day), null)
    assert.equal(ageTip('福仔', day, day), null)
    assert.equal(ageTip('福仔', '2026-12-01', day), null)
  })
})

describe('familyTip', () => {
  const me = { user_id: 1, display_name: '爸爸', is_me: true, count: 20 }
  const mom = { user_id: 2, display_name: '妈妈', is_me: false, count: 20 }
  const noName = { user_id: 3, display_name: '', is_me: false, count: 20 }
  const tip = (fields: Partial<PetStats>) => familyTip('福仔', stats(fields))

  it('只有一个人记过', () => {
    assert.equal(tip({ record_count: 36, recorder_count: 1, top_recorder: me }), '你已经给福仔记了 36 笔，是个称职的铲屎官')
    assert.equal(tip({ record_count: 36, recorder_count: 1, top_recorder: mom }), '妈妈已经给福仔记了 36 笔，是个称职的铲屎官')
    // 记的人已经离开家庭：后端不返回他，top_recorder 是 null
    assert.equal(tip({ record_count: 36, recorder_count: 1 }), '家里已经给福仔记了 36 笔')
  })

  it('好几个人记过：点出记得最多的人；并列、没设称呼时不点名', () => {
    assert.equal(tip({ record_count: 36, recorder_count: 2, top_recorder: mom }), '全家一起给福仔记了 36 笔，妈妈记得最多')
    assert.equal(tip({ record_count: 36, recorder_count: 2, top_recorder: me }), '全家一起给福仔记了 36 笔，你记得最多')
    assert.equal(tip({ record_count: 36, recorder_count: 2 }), '全家一起给福仔记了 36 笔')
    assert.equal(tip({ record_count: 36, recorder_count: 2, top_recorder: noName }), '全家一起给福仔记了 36 笔')
  })

  it('还没有记录时不说', () => {
    assert.equal(tip({}), null)
  })
})

describe('costTip', () => {
  it('今年的合计和平均每天', () => {
    // 11 月 28 日是今年的第 332 天：350 元 / 332 天 ≈ 1.05 元
    assert.equal(costTip('福仔', 35000, '2026-11-28'), '今年在福仔身上花了 ¥350，平均每天 ¥1.1')
    assert.equal(costTip('福仔', 1000, '2026-11-28'), '今年在福仔身上花了 ¥10，平均每天不到 1 毛钱')
  })

  it('年初不到 30 天只说合计；今年没有花费时不说', () => {
    assert.equal(costTip('福仔', 30000, '2026-01-10'), '今年已经在福仔身上花了 ¥300')
    assert.equal(costTip('福仔', 0, '2026-11-28'), null)
  })
})

describe('buildTips / dailyTipIndex', () => {
  const day = '2026-11-28'
  it('顺序固定，没有数据的那条不出现', () => {
    // 没有体重、没有花费，这两条不出现
    const s = stats({ last_visit_on: '2026-07-23', record_count: 3, recorder_count: 1 })
    assert.deepEqual(buildTips(pet('2023-05-01'), [], s, day), [
      '福仔已经 128 天没看过病了，继续保持',
      '福仔今天 1307 天大了，相当于人类 30 岁',
      '家里已经给福仔记了 3 笔',
    ])
    // 统计接口出错（stats 是 null）时，只剩体重和年龄；这里也没填生日，就一条都没有
    assert.deepEqual(buildTips(pet(null), [], null, day), [])
  })

  it('同一天总是同一条，第二天轮到下一条', () => {
    const i = dailyTipIndex(day, 5)
    assert.ok(i >= 0 && i < 5)
    assert.equal(dailyTipIndex(day, 5), i)
    assert.equal(dailyTipIndex(addDays(day, 1), 5), (i + 1) % 5)
    assert.equal(dailyTipIndex(day, 0), 0)
  })
})
