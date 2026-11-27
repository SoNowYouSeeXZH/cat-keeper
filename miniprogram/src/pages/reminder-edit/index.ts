import { RecordType } from '../../types/api'
import { InputEvent, PickerEvent, TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { addDays, addYears, today } from '../../utils/date'
import { RECORD_TYPES } from '../../utils/format'
import { requestReminderSubscribe } from '../../utils/subscribe'
import { confirm, goBack, showError, showSuccess } from '../../utils/ui'
import { PageCustom, PageData } from './index.type'

Page<PageData, PageCustom>({
  data: {
    reminderId: 0,
    status: 'pending',
    petId: 0,
    pets: [],
    petIndex: 0,
    petName: '',
    types: RECORD_TYPES,
    type: 'checkup',
    title: '',
    due_on: addDays(today(), 7),
    originalDueOn: '',
    today: today(),
    maxDate: addYears(today(), 5),
    saving: false,
  },

  // ?id=3 编辑提醒；?petId=1 给这只猫新建提醒，还可以带 &type=vaccine 预先选好类型（猫咪档案的「接下来」会带）
  async onLoad(query) {
    const id = Number(query.id || 0)
    wx.setNavigationBarTitle({ title: id ? '修改提醒' : '新建提醒' })
    try {
      if (id) {
        const r = await api.getReminder(id)
        this.setData({
          reminderId: id,
          status: r.status,
          petId: r.pet_id,
          petName: r.pet_name,
          type: r.type,
          title: r.title,
          due_on: r.due_on,
          originalDueOn: r.due_on,
        })
        return
      }
      const pets = await api.listPets()
      const index = pets.findIndex((p) => p.id === Number(query.petId || 0))
      const preset = RECORD_TYPES.find((t) => t.value === query.type)
      this.setData({ pets, petIndex: index >= 0 ? index : 0, type: preset ? preset.value : this.data.type })
    } catch (err) {
      showError(err)
    }
  },

  __onPetChange(e: PickerEvent) {
    this.setData({ petIndex: Number(e.detail.value) })
  },

  __onTypeTap(e: TapEvent<{ value: RecordType }>) {
    this.setData({ type: e.currentTarget.dataset.value })
  },

  __onTitleInput(e: InputEvent) {
    this.setData({ title: e.detail.value })
  },

  __onDateChange(e: PickerEvent) {
    this.setData({ due_on: String(e.detail.value) })
  },

  async __onSave() {
    if (this.data.saving) return
    const { reminderId, due_on, originalDueOn, title } = this.data
    // 提醒日期在以后（新建，或者改了日期）才需要推送，这时先请求订阅授权。必须是点击后的第一件事
    const willNotify = due_on > today() && (!reminderId || due_on !== originalDueOn)
    if (willNotify) requestReminderSubscribe()

    const pet = this.data.pets[this.data.petIndex]
    if (reminderId && !title.trim()) {
      wx.showToast({ title: '请填写提醒内容', icon: 'none' })
      return
    }
    if (!reminderId && !pet) {
      wx.showToast({ title: '请先添加猫咪', icon: 'none' })
      return
    }

    this.setData({ saving: true })
    try {
      if (reminderId) {
        await api.updateReminder(reminderId, { title, due_on })
      } else {
        await api.createReminder({ pet_id: pet.id, type: this.data.type, title, due_on })
      }
      showSuccess('已保存')
      // saving 不恢复：返回上一页之前的 0.6 秒里按钮一直禁用，不会再保存一次
      setTimeout(goBack, 600)
    } catch (err) {
      this.setData({ saving: false })
      showError(err)
    }
  },

  // 完成提醒 = 去记一笔同类型的记录，保存记录时会把提醒标记为完成。
  // 用 redirectTo 替换当前页：记录保存后直接回到进入提醒页之前的页面
  __onDone() {
    const { petId, type, title, reminderId } = this.data
    wx.redirectTo({
      url: `/pages/record-edit/index?petId=${petId}&type=${type}&title=${encodeURIComponent(title)}&reminderId=${reminderId}`,
    })
  },

  async __onCancelReminder() {
    if (!(await confirm('确定取消这条提醒吗？', '取消提醒', true))) return
    try {
      await api.cancelReminder(this.data.reminderId)
      showSuccess('已取消')
      setTimeout(goBack, 600)
    } catch (err) {
      showError(err)
    }
  },
})
