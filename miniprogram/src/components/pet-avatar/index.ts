interface AvatarData {
  images: { id: number; src: string }[]
  loaded: boolean
  loading: boolean
}

interface AvatarProps extends WechatMiniprogram.Component.PropertyOption {
  src: { type: StringConstructor; value: string }
  petId: { type: NumberConstructor; value: number }
}

interface ImageEvent {
  currentTarget: { dataset: { attempt: number } }
}

interface AvatarMethods extends WechatMiniprogram.Component.MethodOption {
  __reset(): void
  __startAttempt(): void
  __fail(attempt: number, reason: 'image-error' | 'load-timeout'): void
  __clearTimer(): void
  __onLoad(event: ImageEvent): void
  __onError(event: ImageEvent): void
}

interface AvatarInstance {
  __active: boolean
  __source: string
  __petId: number
  __attempt: number
  __failed: boolean
  __retries: number
  __timer: ReturnType<typeof setTimeout> | null
}

const IMAGE_TIMEOUT_MS = 10000
const RETRY_DELAY_MS = 400

Component<AvatarData, AvatarProps, AvatarMethods, [], AvatarInstance>({
  // 不生成额外布局层，让组件里的圆形容器填满首页已有的头像尺寸。
  options: { virtualHost: true },
  properties: {
    src: { type: String, value: '' },
    petId: { type: Number, value: 0 },
  },
  data: { images: [], loaded: false, loading: false },
  observers: {
    'src, petId': function () {
      if (this.__active) this.__reset()
    },
  },
  lifetimes: {
    created() {
      this.__active = false
      this.__source = ''
      this.__petId = -1
      this.__attempt = 0
      this.__failed = false
      this.__retries = 0
      this.__timer = null
    },
    attached() {
      this.__active = true
      this.__reset()
    },
    detached() {
      this.__active = false
      this.__attempt++
      this.__clearTimer()
    },
  },
  methods: {
    __clearTimer() {
      if (this.__timer !== null) clearTimeout(this.__timer)
      this.__timer = null
    },
    __reset() {
      // 同一头像的后台刷新不重启加载，避免正常照片闪回默认图。
      if (this.__source === this.data.src && this.__petId === this.data.petId) return
      this.__clearTimer()
      this.__source = this.data.src
      this.__petId = this.data.petId
      this.__attempt++ // 旧图片的 load/error 不再属于当前头像。
      this.__retries = 0
      this.__failed = false
      this.setData({ images: [], loaded: false, loading: false })
      if (this.__source) this.__startAttempt()
    },
    __startAttempt() {
      if (!this.__active || !this.__source) return
      const attempt = ++this.__attempt
      this.__failed = false
      // id 作为 wx:key。重试同一 src 也会创建新 image 节点，不依赖 setData 相同 URL。
      this.setData({ images: [{ id: attempt, src: this.__source }], loaded: false, loading: true })
      this.__timer = setTimeout(() => this.__fail(attempt, 'load-timeout'), IMAGE_TIMEOUT_MS)
    },
    __fail(attempt: number, reason: 'image-error' | 'load-timeout') {
      if (!this.__active || attempt !== this.__attempt || this.__failed || this.data.loaded) return
      this.__failed = true
      this.__clearTimer()
      // 只记位置和宠物 ID，不记录完整 fileID、临时地址或可能含凭据的错误原文。
      console.warn('头像加载失败', { location: 'home-hero', petId: this.__petId, attempt, reason })
      this.setData({ images: [], loaded: false, loading: false })
      if (this.__retries >= 1) return
      this.__retries++
      this.__timer = setTimeout(() => {
        this.__timer = null
        if (this.__active && attempt === this.__attempt) this.__startAttempt()
      }, RETRY_DELAY_MS)
    },
    __onLoad(event: ImageEvent) {
      const attempt = event.currentTarget.dataset.attempt
      if (!this.__active || attempt !== this.__attempt || this.__failed) return
      this.__clearTimer()
      this.setData({ loaded: true, loading: false })
    },
    __onError(event: ImageEvent) {
      this.__fail(event.currentTarget.dataset.attempt, 'image-error')
    },
  },
})
