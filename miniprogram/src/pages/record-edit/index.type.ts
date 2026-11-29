import { RecordType, Reminder } from '../../types/api'
import { CheckboxGroupEvent, InputEvent, PickerEvent, SwitchEvent, TapEvent } from '../../types/events'
import { TypeOption } from '../../utils/format'

/** 表单内容。体重、花费先按输入框里的文字保存，保存时再换算成克和分 */
export interface RecordForm {
  type: RecordType
  occurred_on: string
  title: string
  weightKg: string
  costYuan: string
  hospital: string
  note: string
}

/** 下次提醒（只在新建记录时出现） */
export interface NextReminderForm {
  enabled: boolean
  due_on: string
  /** 用户手动改过日期后，就不再随类型和记录日期自动变化 */
  touched: boolean
}

/** 「同时完成」列表里的一条待办提醒 */
export interface DoneOption {
  id: number
  title: string
  /** 比如「12月16日 · 20 天后」 */
  dueText: string
  checked: boolean
}

export interface PageData extends WechatMiniprogram.Page.DataOption {
  /** 编辑时是记录 id，新建时是 0 */
  recordId: number
  petId: number
  /** 从提醒的「完成」进入时是提醒 id，保存时和记录一起标记为完成 */
  reminderId: number
  types: TypeOption[]
  form: RecordForm
  /** 保存时提交的照片：已上传的地址（cloud:// 或自己服务器上的），或者刚选、还没上传的本地临时路径 */
  photos: string[]
  /** 页面上显示的照片，和 photos 一一对应：自己服务器上的已经下载成本地文件 */
  photoSrcs: string[]
  maxPhotos: number
  next: NextReminderForm
  /** 这只猫所有的待办提醒（新建记录时才读取），换类型时从这里重新筛出 doneOptions */
  petReminders: Reminder[]
  /** 这只猫同类型的待办提醒，默认勾选，保存时一起标记为完成 */
  doneOptions: DoneOption[]
  titlePlaceholder: string
  /** 疫苗、体检、就诊才显示医院一栏 */
  showHospital: boolean
  /** 家里记过的医院，最近去过的在前，显示在医院输入框下面，点一下就能填上 */
  hospitals: string[]
  today: string
  maxDate: string
  canUpload: boolean
  primaryColor: string
  saving: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __applyType(type: RecordType): void
  __refreshNextDefault(): void
  __loadPetReminders(): Promise<void>
  __refreshDoneOptions(): void
  __onDoneChange(e: CheckboxGroupEvent): void
  __onTypeTap(e: TapEvent<{ value: RecordType }>): void
  __onDateChange(e: PickerEvent): void
  __onTitleInput(e: InputEvent): void
  __onWeightInput(e: InputEvent): void
  __onCostInput(e: InputEvent): void
  __onHospitalInput(e: InputEvent): void
  __onHospitalPick(e: TapEvent<{ name: string }>): void
  __onNoteInput(e: InputEvent): void
  __onAddPhotos(): Promise<void>
  __onRemovePhoto(e: TapEvent<{ index: number }>): void
  __onPreviewPhoto(e: TapEvent<{ index: number }>): void
  __onNextToggle(e: SwitchEvent): void
  __onNextDateChange(e: PickerEvent): void
  __onSave(): Promise<void>
}
