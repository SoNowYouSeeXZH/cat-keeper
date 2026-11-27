/**
 * 页面事件的类型简写。
 * 微信的事件类型泛型参数比较多，这里把常用的几种固定下来，页面里写起来短一些。
 */

/** 点击事件。D 是 wxml 里 data-xxx 传过来的数据，比如 data-id="{{item.id}}" 对应 { id: number } */
export type TapEvent<D extends WechatMiniprogram.IAnyObject = WechatMiniprogram.IAnyObject> =
  WechatMiniprogram.TouchEvent<WechatMiniprogram.IAnyObject, WechatMiniprogram.IAnyObject, D>

/** 输入框、多行输入框的 input 事件 */
export type InputEvent = WechatMiniprogram.Input

/** picker 的 change 事件 */
export type PickerEvent = WechatMiniprogram.PickerChange

/** switch 的 change 事件 */
export type SwitchEvent = WechatMiniprogram.SwitchChange

/** checkbox-group 的 change 事件：detail.value 是所有勾选项的 value（字符串数组） */
export type CheckboxGroupEvent = WechatMiniprogram.CheckboxGroupChange

/** form 的 submit 事件：detail.value 是表单里各个带 name 的输入框的值 */
export type FormSubmitEvent = WechatMiniprogram.FormSubmit

/** 自定义组件用 triggerEvent 发出的事件。D 是 detail 里的数据 */
export type ComponentEvent<D extends WechatMiniprogram.IAnyObject> = WechatMiniprogram.CustomEvent<D>
