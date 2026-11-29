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
    saving: false,
  },

  // 带 id 参数是编辑，不带是新建
  async onLoad(query) {
    const id = Number(query.id || 0)
    wx.setNavigationBarTitle({ title: id ? '编辑猫咪' : '添加猫咪' })
    if (!id) return
    try {
      const pet = await api.getPet(id)
      this.setData({
        petId: id,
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
      })
    } catch (err) {
      showError(err)
    }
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
    if (this.data.saving) return // 防止连点保存两次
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
