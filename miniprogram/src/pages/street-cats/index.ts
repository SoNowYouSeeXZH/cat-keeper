import { today } from '@/utils/date'
import { request } from '@/utils/request'
import type { StreetCat, StreetCatForm, PageData, PageCustom } from './index.type'

const defaultForm = (): StreetCatForm => ({
  nickname: '',
  location: '',
  date: today(),
  description: '',
  photo: '',
})

Page<PageData, PageCustom>({
  data: {
    cats: [],
    total: 0,
    loading: true,
    loaded: false,
    loadError: '',
    showForm: false,
    editingId: null,
    form: defaultForm(),
    uploading: false,
  },

  __loadSeq: 0,
  __destroyed: false,

  onShow() {
    // 首进也会触发 onShow，只在这里加载，避免 onLoad 再发一次。
    this.__loadCats()
  },

  onUnload() {
    this.__destroyed = true
    this.__loadSeq++ // 关闭页面后，不再接收旧列表响应。
  },

  onPullDownRefresh() {
    this.__loadCats().then(() => wx.stopPullDownRefresh())
  },

  __onRetry() {
    if (this.data.loading) return Promise.resolve()
    return this.__loadCats()
  },

  async __loadCats() {
    if (this.__destroyed) return
    const seq = ++this.__loadSeq
    this.setData({ loading: true, loadError: '' })
    try {
      const res = await request<{ cats: StreetCat[]; total: number }>('GET', '/street-cats')
      if (seq !== this.__loadSeq) return
      this.setData({ cats: res.cats, total: res.total, loaded: true })
    } catch (e) {
      if (seq !== this.__loadSeq) return
      console.error('加载街猫列表失败', e)
      const message = e instanceof Error && e.message ? e.message : '加载失败，请稍后重试'
      this.setData({ loadError: this.data.loaded ? `刷新失败，当前为上次内容：${message}` : message })
    } finally {
      if (seq === this.__loadSeq) this.setData({ loading: false })
    }
  },

  __onAddTap() {
    this.setData({ showForm: true, editingId: null, form: defaultForm() })
  },

  __onCardTap(e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as number
    const cat = this.data.cats.find((c) => c.id === id)
    if (!cat) return
    this.setData({
      showForm: true,
      editingId: id,
      form: {
        nickname: cat.nickname,
        location: cat.location,
        date: cat.foundDate,
        description: cat.description,
        photo: cat.photo,
      },
    })
  },

  __onCloseForm() {
    this.setData({ showForm: false, editingId: null, form: defaultForm() })
  },

  __onMaskTap() {
    this.__onCloseForm()
  },

  // 选择照片
  async __onChoosePhoto() {
    const res = await wx.chooseMedia({ count: 1, mediaType: ['image'], sizeType: ['compressed'] })
    if (this.__destroyed) return
    if (!res.tempFiles.length) return
    const tempPath = res.tempFiles[0].tempFilePath
    this.setData({ 'form.photo': tempPath })
  },

  __onRemovePhoto() {
    this.setData({ 'form.photo': '' })
  },

  __onPreviewPhoto() {
    if (this.data.form.photo) {
      wx.previewImage({ urls: [this.data.form.photo], current: this.data.form.photo })
    }
  },

  __onNicknameInput(e: WechatMiniprogram.Input) {
    this.setData({ 'form.nickname': e.detail.value })
  },

  __onLocationInput(e: WechatMiniprogram.Input) {
    this.setData({ 'form.location': e.detail.value })
  },

  __onDateChange(e: WechatMiniprogram.PickerChange) {
    this.setData({ 'form.date': e.detail.value as string })
  },

  __onDescInput(e: WechatMiniprogram.Input) {
    this.setData({ 'form.description': e.detail.value })
  },

  async __onSave() {
    if (this.__destroyed || this.data.uploading) return
    const { form, editingId } = this.data
    if (!form.location.trim()) {
      wx.showToast({ title: '请填写地点', icon: 'none' })
      return
    }
    this.setData({ uploading: true })
    try {
      // 如果有本地图片，先上传到云存储
      let photoUrl = form.photo
      if (photoUrl && photoUrl.startsWith('wxfile://')) {
        photoUrl = await this.__uploadPhoto(photoUrl)
      }
      if (this.__destroyed) return

      const payload = {
        nickname: form.nickname.trim(),
        location: form.location.trim(),
        foundDate: form.date,
        description: form.description.trim(),
        photo: photoUrl,
      }

      if (editingId) {
        await request('PUT', `/street-cats/${editingId}`, payload)
        if (this.__destroyed) return
        wx.showToast({ title: '已更新', icon: 'success' })
      } else {
        await request('POST', '/street-cats', payload)
        if (this.__destroyed) return
        wx.showToast({ title: '已保存', icon: 'success' })
      }
      this.__onCloseForm()
      this.__loadCats()
    } catch (e) {
      if (this.__destroyed) return
      console.error('保存失败', e)
      wx.showToast({ title: '保存失败', icon: 'none' })
    } finally {
      if (!this.__destroyed) this.setData({ uploading: false })
    }
  },

  async __uploadPhoto(tempPath: string): Promise<string> {
    // 压缩图片
    const compressed = await wx.compressImage({ src: tempPath, quality: 60 })
    if (this.__destroyed) throw new Error('页面已关闭')
    const filePath = compressed.tempFilePath

    // 上传到云存储
    const cloudPath = `street-cats/${Date.now()}-${Math.random().toString(36).slice(2)}.jpg`
    const uploadRes = await wx.cloud.uploadFile({ cloudPath, filePath })
    return uploadRes.fileID
  },

  async __onDelete(e: WechatMiniprogram.TouchEvent) {
    if (this.__destroyed) return
    const id = e.currentTarget.dataset.id as number
    const res = await wx.showModal({ title: '确认删除', content: '删除后无法恢复' })
    if (!res.confirm || this.__destroyed) return
    try {
      await request('DELETE', `/street-cats/${id}`)
      if (this.__destroyed) return
      wx.showToast({ title: '已删除', icon: 'success' })
      this.__loadCats()
    } catch (e) {
      if (this.__destroyed) return
      console.error('删除失败', e)
      wx.showToast({ title: '删除失败', icon: 'none' })
    }
  },

  __onPhotoTap(e: WechatMiniprogram.TouchEvent) {
    const url = e.currentTarget.dataset.url as string
    if (url) {
      wx.previewImage({ urls: [url], current: url })
    }
  },
})
