import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { openReminderActions, toReminderItem } from '../../utils/reminder'
import { showError } from '../../utils/ui'
import { PageCustom, PageData } from './index.type'

Page<PageData, PageCustom>({
  data: {
    loaded: false,
    status: 'pending',
    statusTabs: [
      { value: 'pending', label: '待办' },
      { value: 'done', label: '已完成' },
      { value: 'cancelled', label: '已取消' },
    ],
    petId: 0,
    petFilters: [],
    items: [],
  },

  // ?petId=1：从猫咪档案的「接下来」进来，只看这只猫的提醒
  onLoad(query) {
    this.setData({ petId: Number(query.petId || 0) })
  },

  // 用 onShow 而不是 onLoad 加载：从记一笔、改日期回来时列表会刷新
  onShow() {
    this.__load()
  },

  onPullDownRefresh() {
    this.__load().then(() => wx.stopPullDownRefresh())
  },

  async __load() {
    try {
      const { status, petId } = this.data
      const [pets, reminders] = await Promise.all([api.listPets(), api.listReminders({ status })])
      const items = reminders.filter((r) => !petId || r.pet_id === petId).map(toReminderItem)
      // 接口按到期日从早到晚排；已完成和已取消的是历史，最近的排在前面
      if (status !== 'pending') items.reverse()
      // 用 concat 拼接，不用数组展开：原因见 records 页顶部的说明
      const petFilters = pets.length > 1 ? [{ id: 0, name: '全部' }].concat(pets.map((p) => ({ id: p.id, name: p.name }))) : []
      this.setData({ loaded: true, petFilters, items })
    } catch (err) {
      showError(err)
    }
  },

  __onStatusTap(e: TapEvent<{ value: PageData['status'] }>) {
    if (e.currentTarget.dataset.value === this.data.status) return
    // 先清空列表，免得切换时短暂显示上一种状态的提醒
    this.setData({ status: e.currentTarget.dataset.value, items: [], loaded: false })
    this.__load()
  },

  __onPetTap(e: TapEvent<{ id: number }>) {
    if (e.currentTarget.dataset.id === this.data.petId) return
    this.setData({ petId: e.currentTarget.dataset.id })
    this.__load()
  },

  // 待办的弹出操作菜单；已完成的打开完成时记的那条记录；已取消的不能操作
  async __onItemTap(e: TapEvent<{ id: number }>) {
    const r = this.data.items.find((x) => x.id === e.currentTarget.dataset.id)
    if (!r) return
    if (r.status === 'pending') {
      if (await openReminderActions(r)) this.__load()
    } else if (r.doneRecordId) {
      wx.navigateTo({ url: `/pages/record-detail/index?id=${r.doneRecordId}` })
    }
  },

  __onAdd() {
    wx.navigateTo({ url: `/pages/reminder-edit/index?petId=${this.data.petId}` })
  },
})
