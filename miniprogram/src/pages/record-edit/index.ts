import { RecordInput, RecordType, Reminder } from '../../types/api'
import { CheckboxGroupEvent, InputEvent, PickerEvent, SwitchEvent, TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { addDays, dueLabel, formatDate, today } from '../../utils/date'
import { centsToYuan, defaultNextDue, gramsToKg, kgToGrams, RECORD_TYPES, typeLabel, yuanToCents } from '../../utils/format'
import { requestReminderSubscribe } from '../../utils/subscribe'
import { theme } from '../../utils/theme'
import { goBack, isCancel, showError, showSuccess } from '../../utils/ui'
import { canUploadImages, chooseImages, displayImages, isUploaded, uploadImage } from '../../utils/upload'
import { PageCustom, PageData } from './index.type'

const MAX_PHOTOS = 9
const HOSPITAL_TYPES: RecordType[] = ['vaccine', 'checkup', 'visit']

Page<PageData, PageCustom>({
  data: {
    recordId: 0,
    petId: 0,
    reminderId: 0,
    types: RECORD_TYPES,
    form: { type: 'deworm_internal', occurred_on: today(), title: '', weightKg: '', costYuan: '', hospital: '', note: '' },
    photos: [],
    photoSrcs: [],
    maxPhotos: MAX_PHOTOS,
    next: { enabled: false, due_on: today(), touched: false },
    petReminders: [],
    doneOptions: [],
    titlePlaceholder: '',
    showHospital: false,
    hospitals: [],
    today: today(),
    maxDate: addDays(today(), 1),
    canUpload: canUploadImages(),
    primaryColor: theme.primary,
    saving: false,
  },

  /**
   * 三种进入方式：
   * - ?petId=1                          新建记录
   * - ?id=5                             编辑记录
   * - ?petId=1&type=..&title=..&reminderId=3   从提醒的「完成」进入，类型和标题已经填好
   */
  async onLoad(query) {
    const recordId = Number(query.id || 0)
    wx.setNavigationBarTitle({ title: recordId ? '编辑记录' : '记一笔' })
    // 常去的医院只是方便填写，查不到也不影响记录，所以不等它、也不提示错误
    api.hospitals().then((hospitals) => this.setData({ hospitals }), () => undefined)

    if (!recordId) {
      const type = (query.type as RecordType | undefined) || 'deworm_internal'
      this.setData({
        petId: Number(query.petId || 0),
        reminderId: Number(query.reminderId || 0),
        'form.title': query.title ? decodeURIComponent(query.title) : '',
      })
      this.__applyType(type)
      this.__loadPetReminders()
      return
    }

    try {
      const r = await api.getRecord(recordId)
      // 已有的照片先下载成本地文件再显示：iPhone 上直接显示不了 http 的图片（见 displayImage）
      const photoSrcs = await displayImages(r.photos)
      this.setData({
        recordId,
        petId: r.pet_id,
        form: {
          type: r.type,
          occurred_on: r.occurred_on,
          title: r.title,
          weightKg: gramsToKg(r.weight_grams),
          costYuan: centsToYuan(r.cost_cents),
          hospital: r.hospital,
          note: r.note,
        },
        photos: r.photos,
        photoSrcs,
      })
      this.__applyType(r.type)
    } catch (err) {
      showError(err)
    }
  },

  // 换类型时，标题提示、是否显示医院、下次提醒的默认值、「同时完成」列表都跟着变
  __applyType(type: RecordType) {
    this.setData({
      'form.type': type,
      titlePlaceholder: `选填，默认显示「${typeLabel(type)}」`,
      showHospital: HOSPITAL_TYPES.indexOf(type) >= 0,
    })
    this.__refreshNextDefault()
    this.__refreshDoneOptions()
  },

  // 疫苗、驱虫默认打开下次提醒并按周期算好日期；其他类型默认关闭，日期先放在一个月后
  __refreshNextDefault() {
    if (this.data.recordId || this.data.next.touched) return
    const { type, occurred_on } = this.data.form
    const due = defaultNextDue(type, occurred_on)
    this.setData({ next: { enabled: due !== null, due_on: due || addDays(occurred_on, 30), touched: false } })
  },

  // 读这只猫的待办提醒，给「同时完成」列表用。
  // 这一栏只是辅助：读失败就不显示，也不弹错误，照样可以记一笔
  async __loadPetReminders() {
    const all = await api.listReminders({}).catch((): Reminder[] => [])
    this.setData({ petReminders: all.filter((r) => r.pet_id === this.data.petId) })
    this.__refreshDoneOptions()
  },

  // 列出这只猫同类型的待办提醒，默认全部勾选：比如提前驱虫了，原来那条驱虫提醒保存后就不会再推送。
  // 从某条提醒的「完成」进来的，那条保存时一定会完成，不用再列出来
  __refreshDoneOptions() {
    const { petReminders, form, reminderId } = this.data
    const doneOptions = petReminders
      .filter((r) => r.type === form.type && r.id !== reminderId)
      .map((r) => ({ id: r.id, title: r.title, dueText: `${formatDate(r.due_on)} · ${dueLabel(r.due_on).text}`, checked: true }))
    this.setData({ doneOptions })
  },

  // checkbox 的 value 在事件里是字符串，所以和 String(id) 比较
  __onDoneChange(e: CheckboxGroupEvent) {
    const checked = e.detail.value
    this.setData({
      doneOptions: this.data.doneOptions.map((o) => ({
        id: o.id,
        title: o.title,
        dueText: o.dueText,
        checked: checked.indexOf(String(o.id)) >= 0,
      })),
    })
  },

  __onTypeTap(e: TapEvent<{ value: RecordType }>) {
    this.__applyType(e.currentTarget.dataset.value)
  },

  __onDateChange(e: PickerEvent) {
    this.setData({ 'form.occurred_on': String(e.detail.value) })
    this.__refreshNextDefault()
  },

  __onTitleInput(e: InputEvent) {
    this.setData({ 'form.title': e.detail.value })
  },

  __onWeightInput(e: InputEvent) {
    this.setData({ 'form.weightKg': e.detail.value })
  },

  __onCostInput(e: InputEvent) {
    this.setData({ 'form.costYuan': e.detail.value })
  },

  __onHospitalInput(e: InputEvent) {
    this.setData({ 'form.hospital': e.detail.value })
  },

  __onHospitalPick(e: TapEvent<{ name: string }>) {
    this.setData({ 'form.hospital': e.currentTarget.dataset.name })
  },

  __onNoteInput(e: InputEvent) {
    this.setData({ 'form.note': e.detail.value })
  },

  async __onAddPhotos() {
    if (!this.data.canUpload) {
      wx.showToast({ title: '暂时不能上传图片', icon: 'none' })
      return
    }
    const left = MAX_PHOTOS - this.data.photos.length
    if (left <= 0) return
    try {
      const paths = await chooseImages(left)
      // 刚选的本地图片，提交用的和显示用的是同一个路径
      this.setData({ photos: this.data.photos.concat(paths), photoSrcs: this.data.photoSrcs.concat(paths) })
    } catch (err) {
      if (!isCancel(err)) showError(err)
    }
  },

  // 只是从表单里去掉；已上传的照片会在保存成功后由后端删除。提交用的和显示用的两个列表一起去掉
  __onRemovePhoto(e: TapEvent<{ index: number }>) {
    const index = e.currentTarget.dataset.index
    const photos = this.data.photos.slice()
    const photoSrcs = this.data.photoSrcs.slice()
    photos.splice(index, 1)
    photoSrcs.splice(index, 1)
    this.setData({ photos, photoSrcs })
  },

  __onPreviewPhoto(e: TapEvent<{ index: number }>) {
    const urls = this.data.photoSrcs
    wx.previewImage({ urls, current: urls[e.currentTarget.dataset.index] })
  },

  __onNextToggle(e: SwitchEvent) {
    this.setData({ 'next.enabled': e.detail.value, 'next.touched': true })
  },

  __onNextDateChange(e: PickerEvent) {
    this.setData({ 'next.due_on': String(e.detail.value), 'next.touched': true })
  },

  async __onSave() {
    if (this.data.saving) return
    const { recordId, petId, reminderId, form, next } = this.data
    const createReminder = !recordId && next.enabled

    // 第一件事就是请求订阅授权：这个 API 必须由点击直接触发，放到后面的 await 之后会失败
    if (createReminder) requestReminderSubscribe()

    const weight = kgToGrams(form.weightKg)
    const cost = yuanToCents(form.costYuan)
    if (Number.isNaN(weight) || Number.isNaN(cost)) {
      wx.showToast({ title: '体重和花费要填数字', icon: 'none' })
      return
    }
    if (form.type === 'weight' && weight === null) {
      wx.showToast({ title: '称重记录要填写体重', icon: 'none' })
      return
    }

    this.setData({ saving: true })
    try {
      // 按顺序上传新选的照片；已经上传过的直接用
      const fileIDs: string[] = []
      for (const src of this.data.photos) {
        const fileID = isUploaded(src) ? src : await uploadImage(src, 'records')
        fileIDs.push(fileID)
        // 每成功一张就保留结果；后续上传失败时重试不会重复上传前面已经完成的照片
        this.setData({ photos: fileIDs.concat(this.data.photos.slice(fileIDs.length)) })
      }
      const input: RecordInput = {
        type: form.type,
        occurred_on: form.occurred_on,
        title: form.title,
        weight_grams: weight,
        cost_cents: cost,
        hospital: this.data.showHospital ? form.hospital : '',
        note: form.note,
        photos: fileIDs,
      }
      if (createReminder) {
        input.next_reminder = { due_on: next.due_on, title: form.title }
      }
      if (!recordId) {
        // 勾选的提醒，加上从「完成」进来的那条，和记录在同一个请求、同一个事务里标记为完成：
        // 不会出现「记录存了、提醒没完成」，失败后再点保存也不会多出一条记录
        const doneIds = this.data.doneOptions.filter((o) => o.checked).map((o) => o.id)
        if (reminderId) doneIds.push(reminderId)
        if (doneIds.length > 0) input.done_reminder_ids = doneIds
      }

      if (recordId) {
        await api.updateRecord(recordId, input)
      } else {
        await api.createRecord(petId, input)
      }
      showSuccess('已保存')
      // saving 不恢复：返回上一页之前的 0.6 秒里按钮一直禁用，不会再保存一次
      setTimeout(goBack, 600)
    } catch (err) {
      this.setData({ saving: false })
      showError(err)
    }
  },
})
