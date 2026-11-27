import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { formatDate } from '../../utils/date'
import { centsToYuan, gramsToKg, typeIcon, typeLabel } from '../../utils/format'
import { confirm, goBack, showError, showSuccess } from '../../utils/ui'
import { PageCustom, PageData } from './index.type'

Page<PageData, PageCustom>({
  data: {
    recordId: 0,
    record: null,
    petName: '',
    typeLabel: '',
    icon: '',
    title: '',
    dateText: '',
    weightText: '',
    costText: '',
    deleting: false,
  },

  onLoad(query) {
    this.setData({ recordId: Number(query.id || 0) })
  },

  // 从编辑页返回时要显示改过的内容，所以放在 onShow 里加载
  onShow() {
    this.__load()
  },

  async __load() {
    try {
      const r = await api.getRecord(this.data.recordId)
      const pet = await api.getPet(r.pet_id)
      this.setData({
        record: r,
        petName: pet.name,
        typeLabel: typeLabel(r.type),
        icon: typeIcon(r.type),
        title: r.title || typeLabel(r.type),
        dateText: formatDate(r.occurred_on),
        weightText: r.weight_grams === null ? '' : `${gramsToKg(r.weight_grams)} 公斤`,
        costText: r.cost_cents === null ? '' : `¥${centsToYuan(r.cost_cents)}`,
      })
    } catch (err) {
      showError(err)
    }
  },

  // 点照片全屏查看，可以左右滑动看其他照片
  __onPreview(e: TapEvent<{ index: number }>) {
    const urls = this.data.record ? this.data.record.photos : []
    wx.previewImage({ urls, current: urls[e.currentTarget.dataset.index] })
  },

  __onEdit() {
    wx.navigateTo({ url: `/pages/record-edit/index?id=${this.data.recordId}` })
  },

  async __onDelete() {
    if (this.data.deleting) return
    const ok = await confirm('删除后照片也会一起删除，不能恢复。确定删除这条记录吗？', '删除', true)
    if (!ok) return
    this.setData({ deleting: true })
    try {
      await api.deleteRecord(this.data.recordId)
      showSuccess('已删除')
      setTimeout(goBack, 600)
    } catch (err) {
      showError(err)
      this.setData({ deleting: false })
    }
  },
})
