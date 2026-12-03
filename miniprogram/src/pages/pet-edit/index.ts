import { PetInput } from '../../types/api'
import { InputEvent, PickerEvent, SwitchEvent, TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { today } from '../../utils/date'
import { GENDERS } from '../../utils/format'
import { theme } from '../../utils/theme'
import { goBack, isCancel, setCurrentPetId, showError, showSuccess } from '../../utils/ui'
import { canUploadImages, chooseImages, displayImage, isUploaded, uploadImage } from '../../utils/upload'
import { PageCustom, PageData } from './index.type'

Page<PageData, PageCustom>({
  data: {
    petId: 0,
    form: { name: '', breed: '', gender: 'unknown', birthday: '', neutered: false, note: '' },
    avatarSrc: '',
    avatarFile: '',
    genders: GENDERS,
    today: today(),
    canUpload: canUploadImages(),
    primaryColor: theme.primary,
    focusField: '',
    loading: false,
    loadFailed: false,
    saving: false,
  },

  __ready: false,
  __formReady: false,

  // 带 id 参数是编辑，不带是新建；field 只负责定位，不会修改已有资料
  async onLoad(query) {
    const id = Number(query.id || 0)
    wx.setNavigationBarTitle({ title: id ? '编辑猫咪' : '添加猫咪' })
    if (!id) return
    const focusField = query.field === 'birthday' || query.field === 'neutered' ? query.field : ''
    // 先记下编辑的 id，并禁用保存，避免请求尚未完成时把空表单当成新猫提交
    this.setData({ petId: id, focusField, loading: true })
    try {
      const pet = await api.getPet(id)
      this.setData({
        form: {
          name: pet.name,
          breed: pet.breed,
          gender: pet.gender,
          birthday: pet.birthday || '',
          neutered: pet.neutered,
          note: pet.note,
        },
        avatarFile: pet.avatar_file_id,
        avatarSrc: await displayImage(pet.avatar_file_id),
        loading: false,
      }, () => {
        // setData 的回调表示这些资料已经渲染到页面，而不仅是逻辑层的数据变了
        this.__formReady = true
        this.__focusField()
      })
    } catch (err) {
      this.setData({ loading: false, loadFailed: true })
      showError(err)
    }
  },

  onReady() {
    this.__ready = true
    this.__focusField()
  },

  onUnload() {
    // 用户在资料加载完之前返回时，不要让迟到的请求滚动到其他页面
    this.__ready = false
  },

  __focusField() {
    if (!this.__ready || !this.__formReady || !this.data.focusField) return
    wx.pageScrollTo({ selector: `#pet-field-${this.data.focusField}`, duration: 200 })
  },

  // setData 的 key 可以写成 'form.name' 这样的路径，只更新对象里的一个字段
  __onNameInput(e: InputEvent) {
    this.setData({ 'form.name': e.detail.value })
  },

  __onBreedInput(e: InputEvent) {
    this.setData({ 'form.breed': e.detail.value })
  },

  __onNoteInput(e: InputEvent) {
    this.setData({ 'form.note': e.detail.value })
  },

  __onGenderTap(e: TapEvent<{ value: PageData['form']['gender'] }>) {
    this.setData({ 'form.gender': e.currentTarget.dataset.value })
  },

  __onBirthdayChange(e: PickerEvent) {
    this.setData({ 'form.birthday': String(e.detail.value) })
  },

  __onNeuteredChange(e: SwitchEvent) {
    this.setData({ 'form.neutered': e.detail.value })
  },

  // 先只记下本地图片，点保存时才上传：用户中途放弃编辑，就不会在存储里留下没用的图片
  async __onChooseAvatar() {
    if (!this.data.canUpload) {
      wx.showToast({ title: '暂时不能上传图片', icon: 'none' })
      return
    }
    try {
      const [path] = await chooseImages(1)
      if (path) this.setData({ avatarSrc: path, avatarFile: path })
    } catch (err) {
      if (!isCancel(err)) showError(err)
    }
  },

  async __onSave() {
    // 既防止连点，也防止资料还没加载成功时覆盖其他字段
    if (this.data.saving || this.data.loading || this.data.loadFailed) return
    const f = this.data.form
    if (!f.name.trim()) {
      wx.showToast({ title: '请填写名字', icon: 'none' })
      return
    }
    this.setData({ saving: true })
    try {
      let avatar = this.data.avatarFile
      if (avatar && !isUploaded(avatar)) {
        avatar = await uploadImage(avatar, 'avatars')
        // 记下上传后的地址：保存失败（比如重名）后再点保存，不会把同一张图再传一遍。
        // 页面上继续显示刚选的本地图片（avatarSrc 不变），不用换成网络地址重新加载
        this.setData({ avatarFile: avatar })
      }
      const input: PetInput = {
        name: f.name,
        avatar_file_id: avatar,
        breed: f.breed,
        gender: f.gender,
        birthday: f.birthday || null,
        neutered: f.neutered,
        note: f.note,
      }
      if (this.data.petId) {
        await api.updatePet(this.data.petId, input)
      } else {
        const pet = await api.createPet(input)
        setCurrentPetId(pet.id) // 新加的猫设为当前的猫，回到首页就能看到它
      }
      showSuccess('已保存')
      // 稍等一下再返回，让用户看到「已保存」。saving 不恢复：这 0.6 秒里按钮一直禁用，不会再保存一次
      setTimeout(goBack, 600)
    } catch (err) {
      this.setData({ saving: false })
      showError(err)
    }
  },
})
