import { WeightPoint } from '../../types/api'

export interface ComponentData extends WechatMiniprogram.Component.DataOption {
  /** 少于两个点时画不出曲线，显示提示文字 */
  empty: boolean
  startLabel: string
  endLabel: string
  summary: string
}

export interface ComponentProps extends WechatMiniprogram.Component.PropertyOption {
  /** 按日期正序的体重点 */
  points: {
    type: ArrayConstructor
    value: WeightPoint[]
  }
}

export interface ComponentMethods extends WechatMiniprogram.Component.MethodOption {
  __draw(): void
}
