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
  /** 页面上显示的头像：刚选的本地图片，或者已经下载成本地文件的头像；为空时显示默认的猫头图片 */
  avatarSrc: string
  /** 保存时提交的头像：已上传的地址（cloud:// 或自己服务器上的），或者刚选、还没上传的本地临时路径 */
  avatarFile: string
  genders: { value: Gender; label: string }[]
  today: string
  canUpload: boolean
  primaryColor: string
  /** 首页快捷入口要定位的资料字段；普通新建、编辑时为空 */
  focusField: 'birthday' | 'neutered' | ''
  loading: boolean
  loadFailed: boolean
  saving: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  /** 页面首次渲染和资料预填是两件异步工作，两者完成后才能滚动定位 */
  __ready: boolean
  __formReady: boolean
  __focusField(): void
  __onNameInput(e: InputEvent): void
  __onBreedInput(e: InputEvent): void
  __onNoteInput(e: InputEvent): void
  __onGenderTap(e: TapEvent<{ value: Gender }>): void
  __onBirthdayChange(e: PickerEvent): void
  __onNeuteredChange(e: SwitchEvent): void
  __onChooseAvatar(): Promise<void>
  __onSave(): Promise<void>
}
