import { today } from '@/utils/date'
import { ApiError, request } from '@/utils/request'
import { isCancel, showError } from '@/utils/ui'
import { isUploaded, uploadImage } from '@/utils/upload'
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
  __formSeq: 0,
  __savedPhoto: '',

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
    if (this.__destroyed || this.data.uploading) return
    this.__formSeq++
    this.__savedPhoto = ''
    this.setData({ showForm: true, editingId: null, form: defaultForm() })
  },

  __onCardTap(e: WechatMiniprogram.TouchEvent) {
    if (this.__destroyed || this.data.uploading) return
    const id = e.currentTarget.dataset.id as number
    const cat = this.data.cats.find((c) => c.id === id)
    if (!cat) return
    this.__formSeq++
    this.__savedPhoto = cat.photo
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
    if (this.__destroyed || this.data.uploading) return
    this.__formSeq++
    this.__savedPhoto = ''
    this.setData({ showForm: false, editingId: null, form: defaultForm() })
  },

  __onMaskTap() {
    this.__onCloseForm()
  },

  // 选择照片
  async __onChoosePhoto() {
    if (this.__destroyed || this.data.uploading) return
    const seq = ++this.__formSeq
    try {
      const res = await wx.chooseMedia({ count: 1, mediaType: ['image'], sizeType: ['compressed'] })
      // 用户可能在选图返回之前关闭或切换表单，旧照片不能填进新记录。
      if (this.__destroyed || seq !== this.__formSeq || this.data.uploading || !res.tempFiles.length) return
      this.setData({ 'form.photo': res.tempFiles[0].tempFilePath })
    } catch (err) {
      if (!this.__destroyed && seq === this.__formSeq && !isCancel(err)) showError(err)
    }
  },

  __onRemovePhoto() {
    if (this.__destroyed || this.data.uploading) return
    this.__formSeq++
    this.setData({ 'form.photo': '' })
  },

  __onPreviewPhoto() {
    if (this.data.form.photo) {
      wx.previewImage({ urls: [this.data.form.photo], current: this.data.form.photo })
    }
  },

  __onNicknameInput(e: WechatMiniprogram.Input) {
    if (this.data.uploading) return
    this.setData({ 'form.nickname': e.detail.value })
  },

  __onLocationInput(e: WechatMiniprogram.Input) {
    if (this.data.uploading) return
    this.setData({ 'form.location': e.detail.value })
  },

  __onDateChange(e: WechatMiniprogram.PickerChange) {
    if (this.data.uploading) return
    this.setData({ 'form.date': e.detail.value as string })
  },

  __onDescInput(e: WechatMiniprogram.Input) {
    if (this.data.uploading) return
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
    let stage: 'photo' | 'save' = 'save'
    try {
      // 只有持久化地址能直接提交；http://tmp、/tmp 等临时路径也必须先上传。
      let photoUrl = form.photo
      // 兼容旧记录中未更换的远程照片；但历史 http://tmp 临时地址不能当成持久化照片。
      const keepRemotePhoto = photoUrl === this.__savedPhoto && /^https?:\/\/(?!tmp(?:[/:]|$))[^/]+\/.+/.test(photoUrl)
      if (photoUrl && !isUploaded(photoUrl) && !keepRemotePhoto) {
        stage = 'photo'
        photoUrl = await this.__uploadPhoto(photoUrl)
        if (this.__destroyed) return
        // 上传成功先记住地址。后端保存失败时，重试不会再次上传同一张照片。
        this.setData({ 'form.photo': photoUrl })
      }
      if (this.__destroyed) return
      stage = 'save'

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
      // 保存期间禁止关闭表单；只有成功后解除锁，才能关闭当前这一份表单。
      this.setData({ uploading: false })
      this.__onCloseForm()
      this.__loadCats()
    } catch (e) {
      if (this.__destroyed) return
      // 后端的权限、日期等中文错误直接展示；上传失败与保存失败分开提示。
      if (e instanceof ApiError) showError(e)
      else showError(new ApiError(0, stage === 'photo' ? 'PHOTO_UPLOAD_FAILED' : 'STREET_CAT_SAVE_FAILED',
        stage === 'photo' ? '照片上传失败，请稍后重试' : '保存失败，请稍后重试'))
    } finally {
      if (!this.__destroyed) this.setData({ uploading: false })
    }
  },

  async __uploadPhoto(tempPath: string): Promise<string> {
    // 复用记录照片的上传能力，兼容云存储与本地开发，不再维护单独的上传分支。
    return uploadImage(tempPath, 'records', () => !this.__destroyed)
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
      showError(e)
    }
  },

  __onPhotoTap(e: WechatMiniprogram.TouchEvent) {
    const url = e.currentTarget.dataset.url as string
    if (url) {
      wx.previewImage({ urls: [url], current: url })
    }
  },
})
