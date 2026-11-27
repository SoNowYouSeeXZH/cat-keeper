import { Gender } from '../../types/api'
import { InputEvent, PickerEvent, SwitchEvent, TapEvent } from '../../types/events'

/** 表单里的猫咪资料。生日为空字符串表示没填 */
export interface PetForm {
  name: string
  breed: string
  gender: Gender
  birthday: string
  neutered: boolean
  note: string
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  /** 编辑时是猫的 id，新建时是 0 */
  petId: number
  form: PetForm
  /** 头像：已上传的是 cloud:// fileID，刚选的是本地临时路径；为空时显示默认的猫头图片 */
  avatarSrc: string
  genders: { value: Gender; label: string }[]
  today: string
  canUpload: boolean
  primaryColor: string
  saving: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __onNameInput(e: InputEvent): void
  __onBreedInput(e: InputEvent): void
  __onNoteInput(e: InputEvent): void
  __onGenderTap(e: TapEvent<{ value: Gender }>): void
  __onBirthdayChange(e: PickerEvent): void
  __onNeuteredChange(e: SwitchEvent): void
  __onChooseAvatar(): Promise<void>
  __onSave(): Promise<void>
}
