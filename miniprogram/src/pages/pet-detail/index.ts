import { RecordType, Reminder } from '../../types/api'
import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { ageLabel, dueLabel, formatDate } from '../../utils/date'
import { genderLabel, gramsToKg, typeIcon, typeLabel } from '../../utils/format'
import { confirm, setCurrentPetId, showError, showSuccess } from '../../utils/ui'
import { PageCustom, PageData, UpcomingItem } from './index.type'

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

Page<PageData, PageCustom>({
  data: {
    petId: 0,
    pet: null,
    genderText: '',
    ageText: '',
    weightText: '',
    birthdayText: '',
    weights: [],
    upcoming: [],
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
      // 三个请求互不依赖，用 Promise.all 同时发出，比一个接一个快
      const [pet, weights, reminders] = await Promise.all([
        api.getPet(petId),
        api.weights(petId),
        api.listReminders({}),
      ])
      const last = weights[weights.length - 1]
      this.setData({
        pet,
        weights,
        genderText: genderLabel(pet.gender),
        ageText: pet.birthday ? ageLabel(pet.birthday) : '未填写',
        weightText: last ? `${gramsToKg(last.grams)}kg` : '未称重',
        birthdayText: pet.birthday ? formatDate(pet.birthday) : '未填写',
        upcoming: toUpcoming(reminders.filter((r) => r.pet_id === petId)),
      })
      wx.setNavigationBarTitle({ title: pet.name })
    } catch (err) {
      showError(err)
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
