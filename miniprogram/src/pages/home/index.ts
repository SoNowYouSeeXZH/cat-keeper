import { Pet, RecordType, WeightPoint } from '../../types/api'
import { ComponentEvent, TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { setTodoBadge, setUnreadBadge } from '../../utils/badge'
import { addDays, ageLabel, formatDate, greeting, nextBirthday, today } from '../../utils/date'
import { genderLabel, gramsToKg, typeIcon, typeLabel } from '../../utils/format'
import { completeReminder, openReminderActions, ReminderItem, toReminderItem } from '../../utils/reminder'
import { markProfilePrompted, pickCurrentPet, profilePrompted, setCurrentPetId, showError, showSuccess } from '../../utils/ui'
import { BirthdayItem, CurrentPet, PageCustom, PageData } from './index.type'

// 首页列出逾期的和 30 天内到期的提醒
const REMINDER_DAYS = 30
// 生日前 7 天开始在首页提一句
const BIRTHDAY_DAYS = 7

/** 7 天内要过生日的猫，日子近的在前 */
function upcomingBirthdays(pets: Pet[]): BirthdayItem[] {
  const now = today()
  const items: BirthdayItem[] = []
  pets.forEach((p) => {
    const next = p.birthday ? nextBirthday(p.birthday, now) : null
    if (!next || next.days > BIRTHDAY_DAYS) return
    let text = `再过 ${next.days} 天，${p.name}就 ${next.age} 岁了`
    if (next.days === 0) text = `今天是${p.name}的 ${next.age} 岁生日`
    if (next.days === 1) text = `明天是${p.name}的 ${next.age} 岁生日`
    items.push({ id: p.id, days: next.days, text })
  })
  return items.sort((a, b) => a.days - b.days)
}

/** 主卡上要展示的内容 */
function toCurrentPet(p: Pet, weights: WeightPoint[]): CurrentPet {
  const last = weights[weights.length - 1]
  return {
    id: p.id,
    name: p.name,
    avatar: p.avatar_file_id,
    subtitle: [p.breed, genderLabel(p.gender)].filter((s) => s !== '').join(' · '),
    weightText: last ? `${gramsToKg(last.grams)}kg` : '未称重',
    ageText: p.birthday ? ageLabel(p.birthday) : '未填写',
    neuteredText: p.neutered ? '已绝育' : '未绝育',
  }
}

/** 问候语下面那行：有逾期的先说逾期，没有就说最近有几件事 */
function summarize(items: ReminderItem[]): string {
  const overdue = items.filter((r) => r.state === 'overdue').length
  if (overdue > 0) return `有 ${overdue} 件事已经逾期，记得处理`
  if (items.length > 0) return `30 天内有 ${items.length} 件事要做`
  return '最近没有要做的事，好好陪它玩吧'
}

Page<PageData, PageCustom>({
  data: {
    loaded: false,
    greetingText: '',
    summaryText: '',
    pets: [],
    current: null,
    todayItems: [],
    reminders: [],
    recent: [],
    quickTypes: [
      { value: 'deworm_internal', label: '驱虫', icon: typeIcon('deworm_internal') },
      { value: 'weight', label: '称重', icon: typeIcon('weight') },
      { value: 'vaccine', label: '疫苗', icon: typeIcon('vaccine') },
      { value: 'visit', label: '就诊', icon: typeIcon('visit') },
    ],
    birthdays: [],
    profilePrompt: false,
    myUserId: 0,
  },

  onShow() {
    this.__load()
  },

  onPullDownRefresh() {
    this.__load().then(() => wx.stopPullDownRefresh())
  },

  async __load() {
    try {
      const [me, pets] = await Promise.all([api.me(), api.listPets()])
      // 未读消息数只用来更新「我的」tab 的角标，查不到也不影响首页
      api.unreadMessages().then(setUnreadBadge, () => undefined)
      const greetingText = `${greeting()}${me.display_name ? `，${me.display_name}` : ''}`
      // 还没设称呼、也没问过：请用户设一个，家人才认得出是谁。只问一次，可以跳过
      const profilePrompt = me.display_name === '' && !profilePrompted(me.user_id)
      const current = pickCurrentPet(pets)
      if (!current) {
        setTodoBadge(0)
        this.setData({
          loaded: true,
          greetingText,
          pets: [],
          current: null,
          todayItems: [],
          reminders: [],
          recent: [],
          birthdays: [],
          profilePrompt,
          myUserId: me.user_id,
        })
        return
      }
      // 三个请求互不依赖，同时发出
      const [reminders, page, weights] = await Promise.all([
        api.listReminders({ until: addDays(today(), REMINDER_DAYS) }),
        api.listRecords(current.id, { limit: 3 }),
        api.weights(current.id, 3650),
      ])
      const items: ReminderItem[] = reminders.map(toReminderItem)
      // 今天到期和已经逾期的放进顶部的「今天要做」，以后的留在「待办提醒」里，两处不重复
      const todayItems = items.filter((r) => r.state !== 'later')
      setTodoBadge(todayItems.length)
      this.setData({
        loaded: true,
        greetingText,
        summaryText: summarize(items),
        pets: pets.map((p) => ({ id: p.id, name: p.name, avatar: p.avatar_file_id })),
        current: toCurrentPet(current, weights),
        // 提醒是全家所有猫的，所以每条都带上猫的名字
        todayItems,
        reminders: items.filter((r) => r.state === 'later'),
        recent: page.items.map((r) => ({
          id: r.id,
          type: r.type,
          icon: typeIcon(r.type),
          title: r.title || typeLabel(r.type),
          dateText: formatDate(r.occurred_on),
        })),
        birthdays: upcomingBirthdays(pets),
        profilePrompt,
        myUserId: me.user_id,
      })
    } catch (err) {
      showError(err)
    }
  },

  async __onProfileSave(e: ComponentEvent<{ name: string }>) {
    const name = e.detail.name
    if (!name) {
      this.__onProfileSkip() // 什么都没填，当作「以后再说」
      return
    }
    try {
      await api.updateMe(name)
      markProfilePrompted(this.data.myUserId)
      this.setData({ profilePrompt: false })
      showSuccess('已保存')
      this.__load() // 问候语里带上新的称呼
    } catch (err) {
      showError(err) // 保存失败时弹窗留着，改一下可以再试
    }
  },

  // 以后可以在「我的 → 我的称呼」里再设置
  __onProfileSkip() {
    markProfilePrompted(this.data.myUserId)
    this.setData({ profilePrompt: false })
  },

  __onPetTap(e: TapEvent<{ id: number }>) {
    const current = this.data.current
    if (current && e.currentTarget.dataset.id === current.id) {
      this.__onOpenPet() // 点已经选中的猫，打开它的档案
      return
    }
    setCurrentPetId(e.currentTarget.dataset.id)
    this.__load()
  },

  // 点生日那一行，打开这只猫的档案
  __onBirthdayTap(e: TapEvent<{ id: number }>) {
    wx.navigateTo({ url: `/pages/pet-detail/index?id=${e.currentTarget.dataset.id}` })
  },

  __onOpenPet() {
    if (this.data.current) wx.navigateTo({ url: `/pages/pet-detail/index?id=${this.data.current.id}` })
  },

  __onAddPet() {
    wx.navigateTo({ url: '/pages/pet-edit/index' })
  },

  __onQuickAdd(e: TapEvent<{ type: RecordType }>) {
    if (!this.data.current) return
    wx.navigateTo({ url: `/pages/record-edit/index?petId=${this.data.current.id}&type=${e.currentTarget.dataset.type}` })
  },

  async __onReminderTap(e: TapEvent<{ id: number }>) {
    const r = this.data.reminders.find((x) => x.id === e.currentTarget.dataset.id)
    if (r && (await openReminderActions(r))) this.__load()
  },

  async __onTodayTap(e: TapEvent<{ id: number }>) {
    const r = this.data.todayItems.find((x) => x.id === e.currentTarget.dataset.id)
    if (r && (await openReminderActions(r))) this.__load()
  },

  // 「去完成」直接打开记一笔，比先弹操作菜单少点一下
  __onTodayDone(e: TapEvent<{ id: number }>) {
    const r = this.data.todayItems.find((x) => x.id === e.currentTarget.dataset.id)
    if (r) completeReminder(r)
  },

  __onAddReminder() {
    const petId = this.data.current ? this.data.current.id : 0
    wx.navigateTo({ url: `/pages/reminder-edit/index?petId=${petId}` })
  },

  // 首页只列 30 天内的；30 天以后的和已完成、已取消的在「全部提醒」里看
  __onViewAllReminders() {
    wx.navigateTo({ url: '/pages/reminders/index' })
  },

  __onRecentTap(e: TapEvent<{ id: number }>) {
    wx.navigateTo({ url: `/pages/record-detail/index?id=${e.currentTarget.dataset.id}` })
  },

  __onViewAllRecords() {
    wx.switchTab({ url: '/pages/records/index' })
  },
})
