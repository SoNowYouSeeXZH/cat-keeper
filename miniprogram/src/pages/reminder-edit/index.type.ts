import { Pet, RecordType, ReminderStatus } from '../../types/api'
import { InputEvent, PickerEvent, TapEvent } from '../../types/events'
import { TypeOption } from '../../utils/format'

export interface PageData extends WechatMiniprogram.Page.DataOption {
  /** 编辑时是提醒 id，新建时是 0 */
  reminderId: number
  status: ReminderStatus
  /** 编辑时是提醒所属的猫 */
  petId: number
  /** 新建时可选的猫（没归档的） */
  pets: Pet[]
  petIndex: number
  /** 编辑时显示的猫名（编辑时不能换猫） */
  petName: string
  types: TypeOption[]
  type: RecordType
  title: string
  due_on: string
  /** 打开页面时的日期，用来判断用户有没有改日期 */
  originalDueOn: string
  today: string
  maxDate: string
  saving: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __onPetChange(e: PickerEvent): void
  __onTypeTap(e: TapEvent<{ value: RecordType }>): void
  __onTitleInput(e: InputEvent): void
  __onDateChange(e: PickerEvent): void
  __onSave(): Promise<void>
  __onDone(): void
  __onCancelReminder(): Promise<void>
}
