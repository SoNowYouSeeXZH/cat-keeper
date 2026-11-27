import { FormSubmitEvent } from '../../types/events'

// 这个组件没有自己的内部数据，显示什么全由属性决定
export type ComponentData = WechatMiniprogram.Component.DataOption

export interface ComponentProps extends WechatMiniprogram.Component.PropertyOption {
  /** 是否显示弹窗 */
  show: {
    type: BooleanConstructor
    value: boolean
  }
  title: {
    type: StringConstructor
    value: string
  }
  /** 标题下面的说明，为空时不显示 */
  desc: {
    type: StringConstructor
    value: string
  }
  /** 输入框里预先填好的称呼 */
  name: {
    type: StringConstructor
    value: string
  }
  /** 取消按钮的文字，比如「以后再说」 */
  cancelText: {
    type: StringConstructor
    value: string
  }
}

export interface ComponentMethods extends WechatMiniprogram.Component.MethodOption {
  __onSubmit(e: FormSubmitEvent): void
  __onCancel(): void
  __onTouchMove(): void
}
