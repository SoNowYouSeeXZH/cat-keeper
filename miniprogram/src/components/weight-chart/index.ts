import { WeightPoint } from '../../types/api'
import { formatDate } from '../../utils/date'
import { gramsToKg } from '../../utils/format'
import { theme } from '../../utils/theme'
import { ComponentData, ComponentMethods, ComponentProps } from './index.type'

// 第四个类型参数是组件用到的 behaviors，这个组件没有，所以是空数组 []
export type WeightChartEntry = WechatMiniprogram.Component.Instance<ComponentData, ComponentProps, ComponentMethods, []>

type Ctx = WechatMiniprogram.CanvasRenderingContext.CanvasRenderingContext2D

// 画布四周留白（单位 px），给圆点和线条留出空间
const PAD = { left: 8, right: 8, top: 16, bottom: 12 }

/** 'YYYY-MM-DD' → 从 1970 年起的第几天。横坐标按真实日期间隔排，而不是按点的序号等距排 */
function dayNumber(date: string): number {
  const [y, m, d] = date.split('-').map(Number)
  return Date.UTC(y, m - 1, d) / 86400000
}

// 数组的最小值、最大值（调用方保证数组不为空）。
// 不用 Math.min(...nums)：开发者工具的增强编译处理不了数组展开（见 README「本地开发遇到过的问题」）
function minOf(nums: number[]): number {
  return nums.reduce((a, b) => Math.min(a, b))
}

function maxOf(nums: number[]): number {
  return nums.reduce((a, b) => Math.max(a, b))
}

/** 在已经按像素比缩放好的画布上画折线图 */
function render(ctx: Ctx, width: number, height: number, points: WeightPoint[]): void {
  ctx.clearRect(0, 0, width, height)
  const grams = points.map((p) => p.grams)
  let min = minOf(grams)
  let max = maxOf(grams)
  // 体重变化很小时，上下各留 100 克的余量，否则一点点波动也会被画成大起大落
  if (max - min < 200) {
    const mid = (max + min) / 2
    min = mid - 100
    max = mid + 100
  }

  const x0 = PAD.left
  const x1 = width - PAD.right
  const y0 = PAD.top
  const y1 = height - PAD.bottom
  const t0 = dayNumber(points[0].date)
  const span = Math.max(dayNumber(points[points.length - 1].date) - t0, 1)
  const xs = points.map((p) => x0 + ((x1 - x0) * (dayNumber(p.date) - t0)) / span)
  const ys = grams.map((g) => y1 - ((y1 - y0) * (g - min)) / (max - min))

  // 三条水平参考线
  ctx.strokeStyle = theme.border
  ctx.lineWidth = 1
  for (let i = 0; i <= 2; i++) {
    const y = y0 + ((y1 - y0) * i) / 2
    ctx.beginPath()
    ctx.moveTo(x0, y)
    ctx.lineTo(x1, y)
    ctx.stroke()
  }

  // 曲线下方的浅色填充
  ctx.beginPath()
  ctx.moveTo(xs[0], y1)
  xs.forEach((x, i) => ctx.lineTo(x, ys[i]))
  ctx.lineTo(xs[xs.length - 1], y1)
  ctx.closePath()
  ctx.fillStyle = theme.primaryLight
  ctx.fill()

  // 折线
  ctx.beginPath()
  xs.forEach((x, i) => (i === 0 ? ctx.moveTo(x, ys[i]) : ctx.lineTo(x, ys[i])))
  ctx.strokeStyle = theme.primary
  ctx.lineWidth = 2
  ctx.stroke()

  // 每次称重的圆点
  ctx.fillStyle = theme.primary
  xs.forEach((x, i) => {
    ctx.beginPath()
    ctx.arc(x, ys[i], 3, 0, Math.PI * 2)
    ctx.fill()
  })
}

/** 曲线下方的文字说明：最近一次、和最早一次相比的变化、最低和最高 */
function summarize(points: WeightPoint[]): string {
  const first = points[0].grams
  const last = points[points.length - 1].grams
  const diff = last - first
  const sign = diff > 0 ? '+' : ''
  const grams = points.map((p) => p.grams)
  return (
    `最近 ${gramsToKg(last)} 公斤，比最早一次 ${sign}${gramsToKg(diff)} 公斤；` +
    `最低 ${gramsToKg(minOf(grams))}，最高 ${gramsToKg(maxOf(grams))}`
  )
}

Component<ComponentData, ComponentProps, ComponentMethods, []>({
  options: {
    styleIsolation: 'apply-shared',
  },

  properties: {
    points: { type: Array, value: [] },
  },

  data: {
    empty: true,
    startLabel: '',
    endLabel: '',
    summary: '',
  },

  // points 变化时重画（比如新加了一次称重）
  observers: {
    points() {
      this.__draw()
    },
  },

  lifetimes: {
    ready() {
      this.__draw()
    },
  },

  methods: {
    __draw() {
      const points = this.data.points as WeightPoint[]
      if (points.length < 2) {
        this.setData({ empty: true })
        return
      }
      this.setData(
        {
          empty: false,
          startLabel: formatDate(points[0].date),
          endLabel: formatDate(points[points.length - 1].date),
          summary: summarize(points),
        },
        // canvas 用 wx:if 控制显示，要等这次 setData 渲染完、canvas 出现在页面上之后才能拿到它
        () => {
          this.createSelectorQuery()
            .select('#weight-canvas')
            .fields({ node: true, size: true })
            .exec((res) => {
              const target = res[0] as { node?: WechatMiniprogram.Canvas; width: number; height: number } | null
              if (!target || !target.node) return
              const canvas = target.node
              // 画布的实际像素 = 显示尺寸 × 屏幕像素比，否则在高清屏上会发虚
              const dpr = wx.getWindowInfo().pixelRatio
              canvas.width = target.width * dpr
              canvas.height = target.height * dpr
              const ctx = canvas.getContext('2d')
              ctx.scale(dpr, dpr)
              render(ctx, target.width, target.height, points)
            })
        },
      )
    },
  },
})
