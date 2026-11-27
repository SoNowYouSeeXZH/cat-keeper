import { FormSubmitEvent } from '../../types/events'
import { ComponentData, ComponentMethods, ComponentProps } from './index.type'

/**
 * 设置「我在家里的称呼」的弹窗，首页第一次登录时和「我的 → 我的称呼」共用。
 *
 * 输入框用的是 type="nickname"：点进去时键盘上方会出现微信昵称，点一下就能填进来。
 * 这是微信现在唯一允许的拿昵称方式，必须用户自己点，小程序不能直接读取。
 * 第一次点进输入框时，微信会先弹出官方的隐私授权弹窗，用户同意后才会出现昵称
 * （前提是小程序后台的「用户隐私保护指引」里声明了「收集你的昵称、头像」，否则微信会禁用昵称填写）。
 *
 * 组件只负责输入，点保存发出 save 事件（detail.name 是去掉首尾空格后的称呼），由页面去调接口。
 */
Component<ComponentData, ComponentProps, ComponentMethods, []>({
  options: {
    styleIsolation: 'apply-shared', // 让 app.scss 里的 .btn、.muted 等公共样式在组件里也生效
  },

  properties: {
    show: { type: Boolean, value: false },
    title: { type: String, value: '我在家里的称呼' },
    desc: { type: String, value: '' },
    name: { type: String, value: '' },
    cancelText: { type: String, value: '取消' },
  },

  data: {},

  methods: {
    // 用表单提交取输入框的值，而不是监听 input 事件：输入框失去焦点后，微信会检查昵称内容，
    // 不合规时会把输入框清空，提交时拿到的才是最终的值（微信文档推荐的做法）
    __onSubmit(e: FormSubmitEvent) {
      const value: unknown = e.detail.value.name
      const name = typeof value === 'string' ? value.trim() : ''
      this.triggerEvent('save', { name })
    },

    __onCancel() {
      this.triggerEvent('cancel')
    },

    // 弹窗打开时，手指在上面滑动不要带着后面的页面一起滚。wxml 里用 catchtouchmove 拦住，这里什么都不用做
    __onTouchMove() {},
  },
})
