import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { formatDate } from '../../utils/date'
import { centsToYuan, gramsToKg, typeIcon, typeLabel } from '../../utils/format'
import { confirmDeleteRecord } from '../../utils/record'
import { goBack, hintLearned, isCancel, markHintLearned, showError, showSuccess } from '../../utils/ui'
import { displayImages, saveImageToAlbum } from '../../utils/upload'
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
    photoSrcs: [],
    photoHint: false,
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
        // 照片先下载成本地文件再显示：iPhone 上直接显示不了 http 的图片（见 displayImage）
        photoSrcs: await displayImages(r.photos),
        photoHint: !hintLearned('photo'),
      })
    } catch (err) {
      showError(err)
    }
  },

  // 点照片全屏查看，可以左右滑动看其他照片
  __onPreview(e: TapEvent<{ index: number }>) {
    const urls = this.data.photoSrcs
    wx.previewImage({ urls, current: urls[e.currentTarget.dataset.index] })
  },

  // 长按照片：保存到手机相册。长按之后就不会再触发这张照片的点击（全屏查看）
  async __onPhotoLongPress(e: TapEvent<{ index: number }>) {
    markHintLearned('photo')
    this.setData({ photoHint: false })
    const src = this.data.record ? this.data.record.photos[e.currentTarget.dataset.index] : ''
    if (!src) return
    try {
      await wx.showActionSheet({ itemList: ['保存到手机'] })
      if (await saveImageToAlbum(src)) showSuccess('已保存到相册')
    } catch (err) {
      if (!isCancel(err)) showError(err)
    }
  },

  __onEdit() {
    wx.navigateTo({ url: `/pages/record-edit/index?id=${this.data.recordId}` })
  },

  async __onDelete() {
    if (this.data.deleting) return
    if (!(await confirmDeleteRecord())) return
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
