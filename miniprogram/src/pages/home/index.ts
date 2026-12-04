import { Pet, RecordType, WeightPoint } from '../../types/api'
import { ComponentEvent, TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { setTodoBadge, setUnreadBadge } from '../../utils/badge'
import { addDays, ageLabel, formatDate, greeting, nextBirthday, today } from '../../utils/date'
import { genderLabel, gramsToKg, typeIcon, typeLabel } from '../../utils/format'
import { openRecordActions } from '../../utils/record'
import { cancelReminder, completeReminder, openReminderActions, ReminderItem, toReminderItem } from '../../utils/reminder'
import { petTitleColor } from '../../utils/theme'
import { buildTips, dailyTipIndex } from '../../utils/tips'
import {
  hintLearned,
  isCancel,
  markHintLearned,
  markProfilePrompted,
  pickCurrentPet,
  profilePrompted,
  setCurrentPetId,
  showError,
  showSuccess,
} from '../../utils/ui'
import { displayImages } from '../../utils/upload'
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

/** 主卡上要展示的内容。avatar 是已经换成能显示的头像地址（见 displayImage） */
function toCurrentPet(p: Pet, weights: WeightPoint[], avatar: string): CurrentPet {
  const last = weights[weights.length - 1]
  return {
    id: p.id,
    name: p.name,
    avatar,
    titleColor: petTitleColor(p.id),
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
    loading: true,
    loadError: '',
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
    tips: [],
    tipIndex: 0,
    petHint: false,
    reminderHint: false,
    recordHint: false,
    profilePrompt: false,
    myUserId: 0,
  },

  __loadSeq: 0,

  onShow() {
    this.__load()
  },

  onUnload() {
    this.__loadSeq++ // 页面销毁后，未完成的请求不能再更新它。
  },

  onPullDownRefresh() {
    this.__load().then(() => wx.stopPullDownRefresh())
  },

  __onRetry() {
    if (this.data.loading) return Promise.resolve()
    return this.__load()
  },

  async __load() {
    const seq = ++this.__loadSeq
    // 登录也可能要等待，先展示骨架；刷新不清空已成功的内容。
    this.setData({ loading: true, loadError: '' })
    try {
      const [me, pets] = await Promise.all([api.me(), api.listPets()])
      if (seq !== this.__loadSeq) return
      // 未读消息数只用来更新「我的」tab 的角标，查不到也不影响首页
      api.unreadMessages().then((count) => {
        if (seq === this.__loadSeq) setUnreadBadge(count)
      }, () => undefined)
      const greetingText = `${greeting()}${me.display_name ? `，${me.display_name}` : ''}`
      // 还没设称呼、也没问过：请用户设一个，家人才认得出是谁。只问一次，可以跳过
      const profilePrompt = me.display_name === '' && !profilePrompted(me.user_id)
      const current = pickCurrentPet(pets)
      if (!current) {
        if (seq !== this.__loadSeq) return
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
          tips: [],
          tipIndex: 0,
          profilePrompt,
          myUserId: me.user_id,
        })
        return
      }
      // 四个请求互不依赖，同时发出；头像也同时下载成本地文件（iPhone 上直接显示不了 http 的图片，见 displayImage）。
      // 提醒和记录失败不能冒充空数据；统计仅用于补充「小发现」，失败仍可展示其他内容。
      const [reminders, page, weights, stats, avatars] = await Promise.all([
        api.listReminders({ until: addDays(today(), REMINDER_DAYS) }),
        api.listRecords(current.id, { limit: 3 }),
        api.weights(current.id, 3650),
        api.stats(current.id).catch(() => null),
        displayImages(pets.map((p) => p.avatar_file_id)),
      ])
      if (seq !== this.__loadSeq) return
      const items: ReminderItem[] = reminders.map(toReminderItem)
      // 今天到期和已经逾期的放进顶部的「今天要做」，以后的留在「待办提醒」里，两处不重复
      const todayItems = items.filter((r) => r.state !== 'later')
      setTodoBadge(todayItems.length)
      const tips = buildTips(current, weights, stats, today())
      // 同一只猫刷新时（比如从别的页面回来），停在刚才看的那条；第一次加载或者换了猫，从今天轮到的那条开始
      const prev = this.data.current
      const keepTip = prev !== null && prev.id === current.id && this.data.tipIndex < tips.length
      this.setData({
        loaded: true,
        greetingText,
        summaryText: summarize(items),
        pets: pets.map((p, i) => ({ id: p.id, name: p.name, avatar: avatars[i], titleColor: petTitleColor(p.id) })),
        // current 是从 pets 里挑出来的同一个对象，所以能用 indexOf 找到它的头像
        current: toCurrentPet(current, weights, avatars[pets.indexOf(current)]),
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
        tips,
        tipIndex: keepTip ? this.data.tipIndex : dailyTipIndex(today(), tips.length),
        // 三种长按各有一行提示，用户长按过一次就不再显示
        petHint: !hintLearned('pet'),
        reminderHint: !hintLearned('reminder'),
        recordHint: !hintLearned('record'),
        profilePrompt,
        myUserId: me.user_id,
      })
    } catch (err) {
      if (seq !== this.__loadSeq) return
      const message = err instanceof Error && err.message ? err.message : '加载失败，请稍后重试'
      this.setData({ loadError: this.data.loaded ? `刷新失败，当前为上次内容：${message}` : message })
    } finally {
      // 旧请求结束不能关闭新请求的骨架。
      if (seq === this.__loadSeq) this.setData({ loading: false })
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

  // 长按猫咪头像：查看档案或编辑资料。不用先切换成当前的猫
  async __onPetLongPress(e: TapEvent<{ id: number }>) {
    markHintLearned('pet')
    this.setData({ petHint: false })
    const id = e.currentTarget.dataset.id
    try {
      const { tapIndex } = await wx.showActionSheet({ itemList: ['查看档案', '编辑资料'] })
      const page = tapIndex === 0 ? 'pet-detail' : 'pet-edit'
      wx.navigateTo({ url: `/pages/${page}/index?id=${id}` })
    } catch (err) {
      if (!isCancel(err)) showError(err)
    }
  },

  // 长按「今天要做」或「待办提醒」里的一条：和点一下一样，弹出完成 / 改日期 / 取消
  async __onReminderLongPress(e: TapEvent<{ id: number }>) {
    markHintLearned('reminder')
    this.setData({ reminderHint: false })
    const id = e.currentTarget.dataset.id
    const r = this.data.todayItems.find((x) => x.id === id) || this.data.reminders.find((x) => x.id === id)
    if (r && (await openReminderActions(r))) this.__load()
  },

  // 长按「最近记录」里的一条：编辑或删除，删掉后刷新首页
  async __onRecentLongPress(e: TapEvent<{ id: number }>) {
    markHintLearned('record')
    this.setData({ recordHint: false })
    if (await openRecordActions(e.currentTarget.dataset.id)) this.__load()
  },

  // 点生日那一行，打开这只猫的档案
  __onBirthdayTap(e: TapEvent<{ id: number }>) {
    wx.navigateTo({ url: `/pages/pet-detail/index?id=${e.currentTarget.dataset.id}` })
  },

  // 点「小发现」换下一条，到最后一条后回到第一条
  __onTipTap() {
    const count = this.data.tips.length
    if (count < 2) return
    this.setData({ tipIndex: (this.data.tipIndex + 1) % count })
  },

  __onOpenPet() {
    if (this.data.current) wx.navigateTo({ url: `/pages/pet-detail/index?id=${this.data.current.id}` })
  },

  // 从首页体重卡片直接开始记录当前猫咪的称重，少绕一步进入猫咪档案
  __onAddWeight() {
    if (this.data.current) {
      wx.navigateTo({ url: `/pages/record-edit/index?petId=${this.data.current.id}&type=weight` })
    }
  },

  // 年龄由生日计算；这两个入口都编辑当前猫咪的资料，并告诉编辑页要定位哪个字段
  __onEditPetField(e: TapEvent<{ field: 'birthday' | 'neutered' }>) {
    if (!this.data.current) return
    const field = e.currentTarget.dataset.field
    if (field !== 'birthday' && field !== 'neutered') return
    wx.navigateTo({ url: `/pages/pet-edit/index?id=${this.data.current.id}&field=${field}` })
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

  async __onReminderCancel(e: TapEvent<{ id: number }>) {
    const id = e.currentTarget.dataset.id
    const r = this.data.todayItems.find((x) => x.id === id) || this.data.reminders.find((x) => x.id === id)
    if (r && (await cancelReminder(r))) this.__load()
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
