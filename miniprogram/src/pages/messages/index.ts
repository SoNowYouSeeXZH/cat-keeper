import { Message } from '../../types/api'
import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { timeLabel } from '../../utils/date'
import { typeIcon } from '../../utils/format'
import { showError } from '../../utils/ui'
import { MessageItem, PageCustom, PageData } from './index.type'

const PAGE_SIZE = 20

function toItem(m: Message): MessageItem {
  return {
    id: m.id,
    kind: m.kind,
    type: m.type,
    icon: typeIcon(m.type),
    content: m.content,
    timeText: timeLabel(m.created_at),
    unread: !m.read,
    reminderId: m.reminder_id || 0,
    recordId: m.record_id || 0,
  }
}

Page<PageData, PageCustom>({
  data: {
    loaded: false,
    items: [],
    cursor: '',
    loading: false,
    finished: false,
  },

  // 先把第一页显示出来（未读的带小红点），再把全部消息标记为已读。
  // 回到「我的」页时，那里的 onShow 会重新查未读数，角标就消失了
  onLoad() {
    this.__reload().then(() => api.readMessages().catch(() => undefined))
  },

  onPullDownRefresh() {
    this.__reload().then(() => wx.stopPullDownRefresh())
  },

  // 滚动到底部时加载下一页
  onReachBottom() {
    this.__loadMore()
  },

  async __reload() {
    this.setData({ items: [], cursor: '', finished: false })
    await this.__loadMore()
    this.setData({ loaded: true })
  },

  async __loadMore() {
    if (this.data.loading || this.data.finished) return
    this.setData({ loading: true })
    try {
      const page = await api.listMessages({ cursor: this.data.cursor || undefined, limit: PAGE_SIZE })
      this.setData({
        items: this.data.items.concat(page.items.map(toItem)),
        cursor: page.next_cursor,
        finished: page.next_cursor === '',
      })
    } catch (err) {
      showError(err)
    } finally {
      this.setData({ loading: false })
    }
  },

  // 提醒类的消息打开那条提醒（已完成、已取消的会显示当前状态）；记一笔的消息打开那条记录
  __onItemTap(e: TapEvent<{ id: number }>) {
    const m = this.data.items.find((x) => x.id === e.currentTarget.dataset.id)
    if (!m) return
    if (m.kind === 'record_created') {
      if (!m.recordId) {
        wx.showToast({ title: '这条记录已经删除了', icon: 'none' })
        return
      }
      wx.navigateTo({ url: `/pages/record-detail/index?id=${m.recordId}` })
      return
    }
    if (m.reminderId) wx.navigateTo({ url: `/pages/reminder-edit/index?id=${m.reminderId}` })
  },
})
