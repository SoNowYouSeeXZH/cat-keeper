interface StateData {
  slots: number[]
  quickSlots: number[]
}

interface StateProps extends WechatMiniprogram.Component.PropertyOption {
  variant: { type: StringConstructor; value: 'home' | 'records' | 'street' | 'mine' }
  loading: { type: BooleanConstructor; value: boolean }
  error: { type: StringConstructor; value: string }
}

interface StateMethods extends WechatMiniprogram.Component.MethodOption {
  __onRetry(): void
}

// 组件只负责展示，重试哪个请求由页面决定。
Component<StateData, StateProps, StateMethods, []>({
  properties: {
    variant: { type: String, value: 'home' },
    loading: { type: Boolean, value: false },
    error: { type: String, value: '' },
  },
  data: {
    slots: [0, 1, 2],
    quickSlots: [0, 1, 2, 3],
  },
  methods: {
    __onRetry() {
      if (!this.data.loading) this.triggerEvent('retry')
    },
  },
})
