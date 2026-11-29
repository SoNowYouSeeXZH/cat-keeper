import { CostSummary, RecordType, Reminder } from '../../types/api'
import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { ageLabel, dueLabel, formatDate, today } from '../../utils/date'
import { centsToYuan, genderLabel, gramsToKg, typeIcon, typeLabel } from '../../utils/format'
import { petTitleColor } from '../../utils/theme'
import { confirm, isCancel, setCurrentPetId, showError, showSuccess } from '../../utils/ui'
import { displayImage } from '../../utils/upload'
import { CostView, PageCustom, PageData, UpcomingItem } from './index.type'

// 「接下来」只看这三种有固定周期的事
const UPCOMING_TYPES: RecordType[] = ['vaccine', 'deworm_internal', 'deworm_external']

/** 格子很窄：今年的写「12月16日」，不是今年的写「2027-11-27」，都不会折行 */
function shortDate(s: string): string {
  return s.slice(0, 4) === String(new Date().getFullYear()) ? formatDate(s) : s
}

/** reminders 是这只猫的待办提醒，接口已按到期日从早到晚排好，所以每种类型取第一条 */
function toUpcoming(reminders: Reminder[]): UpcomingItem[] {
  return UPCOMING_TYPES.map((type) => {
    const r = reminders.find((x) => x.type === type)
    const due = r ? dueLabel(r.due_on) : null
    return {
      type,
      label: typeLabel(type),
      icon: typeIcon(type),
      reminderId: r ? r.id : 0,
      dateText: r ? shortDate(r.due_on) : '未设置',
      dueText: due ? due.text : '',
      overdue: due ? due.overdue : false,
    }
  })
}

/** 接口返回的花费汇总 → 花费卡片上显示的内容 */
function toCostView(sum: CostSummary): CostView {
  const thisYear = Number(today().slice(0, 4))
  // 今年还没有花费记录时也放进可选年份里，从往年能切回来
  const years = sum.years.indexOf(thisYear) >= 0 ? sum.years : [thisYear].concat(sum.years)
  return {
    year: sum.year,
    totalText: `¥${centsToYuan(sum.total_cents)}`,
    countText: `共 ${sum.count} 笔`,
    rows: sum.by_type.map((c) => ({
      type: c.type,
      label: typeLabel(c.type),
      icon: typeIcon(c.type),
      amountText: `¥${centsToYuan(c.total_cents)}`,
      countText: `${c.count} 笔`,
      percent: sum.total_cents > 0 ? Math.max(2, Math.round((c.total_cents / sum.total_cents) * 100)) : 0,
    })),
    years: years.slice().sort((a, b) => b - a),
  }
}

Page<PageData, PageCustom>({
  data: {
    petId: 0,
    pet: null,
    avatarSrc: '',
    titleColor: '',
    genderText: '',
    ageText: '',
    weightText: '',
    birthdayText: '',
    weights: [],
    upcoming: [],
    cost: null,
  },

  onLoad(query) {
    this.setData({ petId: Number(query.id || 0) })
  },

  // 用 onShow 而不是 onLoad 加载：从编辑页、记录页返回时数据会刷新
  onShow() {
    this.__load()
  },

  async __load() {
    try {
      const petId = this.data.petId
      // 切换过花费的年份，刷新时还看那一年
      const costYear = this.data.cost ? this.data.cost.year : undefined
      // 四个请求互不依赖，用 Promise.all 同时发出，比一个接一个快。
      // 花费只是附加信息，查不到时不显示那张卡片，不影响档案的其他内容
      const [pet, weights, reminders, costs] = await Promise.all([
        api.getPet(petId),
        api.weights(petId),
        api.listReminders({}),
        api.costs(petId, costYear).catch(() => null),
      ])
      const last = weights[weights.length - 1]
      // 头像先下载成本地文件再显示：iPhone 上直接显示不了 http 的图片（见 displayImage）
      const avatarSrc = await displayImage(pet.avatar_file_id)
      this.setData({
        pet,
        avatarSrc,
        titleColor: petTitleColor(pet.id),
        weights,
        genderText: genderLabel(pet.gender),
        ageText: pet.birthday ? ageLabel(pet.birthday) : '未填写',
        weightText: last ? `${gramsToKg(last.grams)}kg` : '未称重',
        birthdayText: pet.birthday ? formatDate(pet.birthday) : '未填写',
        upcoming: toUpcoming(reminders.filter((r) => r.pet_id === petId)),
        cost: costs ? toCostView(costs) : null,
      })
      wx.setNavigationBarTitle({ title: pet.name })
    } catch (err) {
      showError(err)
    }
  },

  // 切换花费统计的年份。操作菜单最多 6 项，年份多的话只列最近 6 年
  async __onCostYearTap() {
    const cost = this.data.cost
    if (!cost || cost.years.length < 2) return
    const years = cost.years.slice(0, 6)
    try {
      const { tapIndex } = await wx.showActionSheet({ itemList: years.map((y) => `${y}年`) })
      const sum = await api.costs(this.data.petId, years[tapIndex])
      this.setData({ cost: toCostView(sum) })
    } catch (err) {
      // 点了菜单外面、关掉菜单也会走到这里，这种情况不提示
      if (!isCancel(err)) showError(err)
    }
  },

  // 已经有提醒的打开它（可以改日期、完成、取消）；还没设置的新建一条这个类型的提醒
  __onUpcomingTap(e: TapEvent<{ type: RecordType }>) {
    const item = this.data.upcoming.find((u) => u.type === e.currentTarget.dataset.type)
    if (!item) return
    const url = item.reminderId
      ? `/pages/reminder-edit/index?id=${item.reminderId}`
      : `/pages/reminder-edit/index?petId=${this.data.petId}&type=${item.type}`
    wx.navigateTo({ url })
  },

  __onViewReminders() {
    wx.navigateTo({ url: `/pages/reminders/index?petId=${this.data.petId}` })
  },

  __onAddRecord() {
    wx.navigateTo({ url: `/pages/record-edit/index?petId=${this.data.petId}` })
  },

  // 「记录」是 tab 页，switchTab 不能带参数，所以先把这只猫设为当前的猫
  __onViewRecords() {
    setCurrentPetId(this.data.petId)
    wx.switchTab({ url: '/pages/records/index' })
  },

  __onEdit() {
    wx.navigateTo({ url: `/pages/pet-edit/index?id=${this.data.petId}` })
  },

  async __onToggleArchive() {
    const pet = this.data.pet
    if (!pet) return
    if (pet.archived) {
      try {
        await api.unarchivePet(pet.id)
        showSuccess('已取消归档')
        this.__load()
      } catch (err) {
        showError(err)
      }
      return
    }
    const ok = await confirm(`归档后，${pet.name}的记录都会保留，但不能再新增记录，待办提醒也会取消。确定归档吗？`, '归档', true)
    if (!ok) return
    try {
      await api.archivePet(pet.id)
      showSuccess('已归档')
      this.__load()
    } catch (err) {
      showError(err)
    }
  },
})
