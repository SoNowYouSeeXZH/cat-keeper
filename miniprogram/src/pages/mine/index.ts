import { config } from '../../config'
import { ComponentEvent, TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { setTodoBadge, setUnreadBadge } from '../../utils/badge'
import { today } from '../../utils/date'
import { devOpenId, ensureSession } from '../../utils/request'
import { addReminderCredit } from '../../utils/subscribe'
import { theme } from '../../utils/theme'
import { confirm, initialOf, setCurrentPetId, showError, showSuccess } from '../../utils/ui'
import { MemberItem, PageCustom, PageData } from './index.type'

/** 退出家庭、注销、切换模拟用户之后，重新登录并从首页重新开始 */
async function restart(): Promise<void> {
  await ensureSession(true)
  wx.reLaunch({ url: '/pages/home/index' })
}

Page<PageData, PageCustom>({
  data: {
    loading: true,
    loadError: '',
    loaded: false,
    householdName: '',
    myUserId: 0,
    myName: '',
    isOwner: false,
    members: [],
    archivedPets: [],
    unread: 0,
    unreadKnown: false,
    unreadError: false,
    credit: null,
    devMode: config.devMode,
    devMockUser: config.devMode && !config.devWxLogin,
    devOpenId: '',
    nameSheet: false,
  },

  __loadSeq: 0,

  onShow() {
    this.__load()
  },

  onUnload() {
    this.__loadSeq++ // 注销或重新进入后，旧响应不能回写已销毁的页面。
  },

  __onRetry() {
    if (this.data.loading) return Promise.resolve()
    return this.__load()
  },

  async __load() {
    const seq = ++this.__loadSeq
    this.setData({ loading: true, loadError: '' })
    try {
      const [me, household, archived, credit, unread] = await Promise.all([
        api.me(),
        api.household(),
        api.listPets(true),
        // 附加信息失败时保留旧值，不让额度或角标接口拖住家庭信息的展示。
        api.subscription().catch(() => this.data.credit),
        api.unreadMessages().catch(() => null),
      ])
      if (seq !== this.__loadSeq) return
      const isOwner = me.role === 'owner'
      const members: MemberItem[] = household.members.map((m) => {
        let action: MemberItem['action'] = ''
        if (isOwner && !m.is_me) action = 'remove'
        if (!isOwner && m.is_me) action = 'leave'
        const name = m.display_name || '家人'
        return {
          userId: m.user_id,
          name,
          initial: initialOf(name),
          roleText: m.role === 'owner' ? '主人' : '家人',
          isMe: m.is_me,
          action,
        }
      })
      this.setData({
        loaded: true,
        householdName: household.name,
        myUserId: me.user_id,
        myName: me.display_name,
        isOwner,
        members,
        archivedPets: archived.map((p) => ({ id: p.id, name: p.name })),
        unread: unread === null ? this.data.unread : unread,
        unreadKnown: unread !== null || this.data.unreadKnown,
        unreadError: unread === null,
        // 服务端配了模板、小程序也填了模板 ID，才能弹授权和推送
        credit: credit && credit.enabled && config.reminderTemplateId ? credit : null,
        devOpenId: devOpenId(),
      })
      // 失败不是 0 条消息；不要清掉其他 tab 刚更新的角标。
      if (unread !== null) setUnreadBadge(unread)
      // 待办角标属于附加信息，不参与本页内容的成功判断。
      api.listReminders({ until: today() }).then((items) => {
        if (seq === this.__loadSeq) setTodoBadge(items.length)
      }, () => undefined)
    } catch (err) {
      if (seq !== this.__loadSeq) return
      const message = err instanceof Error && err.message ? err.message : '加载失败，请稍后重试'
      this.setData({ loadError: this.data.loaded ? `刷新失败，当前为上次内容：${message}` : message })
    } finally {
      if (seq === this.__loadSeq) this.setData({ loading: false })
    }
  },

  __onOpenMessages() {
    wx.navigateTo({ url: '/pages/messages/index' })
  },

  // 只有主人能改家庭名称。名称显示在这一页和邀请卡片里
  async __onRenameHousehold() {
    if (!this.data.isOwner) return
    try {
      const res = await wx.showModal({
        title: '家庭名称',
        editable: true,
        placeholderText: '比如：福仔的家',
        content: this.data.householdName,
      })
      if (!res.confirm) return
      const name = (res.content || '').trim()
      if (!name) {
        wx.showToast({ title: '名称不能为空', icon: 'none' })
        return
      }
      const household = await api.renameHousehold(name)
      this.setData({ householdName: household.name })
      showSuccess('已修改')
    } catch (err) {
      showError(err)
    }
  },

  // 称呼会显示在家庭成员列表和邀请卡片里
  __onEditName() {
    this.setData({ nameSheet: true })
  },

  async __onNameSave(e: ComponentEvent<{ name: string }>) {
    try {
      // 可以清空：没有称呼时，家人列表里显示「家人」
      await api.updateMe(e.detail.name)
      this.setData({ nameSheet: false })
      showSuccess('已修改')
      this.__load()
    } catch (err) {
      showError(err) // 保存失败时弹窗留着，改一下可以再试
    }
  },

  __onNameCancel() {
    this.setData({ nameSheet: false })
  },

  async __onMemberTap(e: TapEvent<{ id: number }>) {
    const m = this.data.members.find((x) => x.userId === e.currentTarget.dataset.id)
    if (!m || !m.action) return
    try {
      if (m.action === 'remove') {
        if (!(await confirm(`把「${m.name}」移出家庭吗？移出后对方就看不到这个家庭的猫了。`, '移出', true))) return
        await api.removeMember(m.userId)
        showSuccess('已移出')
        this.__load()
        return
      }
      if (!(await confirm('退出后你将看不到这个家庭的猫，需要家人重新邀请才能回来。确定退出吗？', '退出', true))) return
      await api.removeMember(this.data.myUserId)
      await restart()
    } catch (err) {
      showError(err)
    }
  },

  __onArchivedTap(e: TapEvent<{ id: number }>) {
    wx.navigateTo({ url: `/pages/pet-detail/index?id=${e.currentTarget.dataset.id}` })
  },

  // 一次性订阅每允许一次只能推送一条，所以让用户可以多存几次。
  // addReminderCredit 必须是点击后的第一句（原因见 utils/subscribe.ts）
  async __onAddCredit() {
    try {
      const remaining = await addReminderCredit()
      if (remaining === null) {
        wx.showToast({ title: '没有允许，这次没存上', icon: 'none' })
        return
      }
      this.setData({ 'credit.remaining': remaining })
      // 带图标的提示最多显示 7 个字，这句话更长，所以不带图标
      wx.showToast({ title: `已存好，还能推送 ${remaining} 次`, icon: 'none' })
    } catch (err) {
      // 20004：用户在设置里关掉了这个小程序的订阅消息总开关，弹窗不会出现，引导他去打开
      if ((err as { errCode?: unknown } | null)?.errCode === 20004) {
        const res = await wx.showModal({
          title: '订阅消息已关闭',
          content: '你关闭了这个小程序的订阅消息，打开后才能收到到期提醒。',
          confirmText: '去设置',
        })
        // openSetting 要由用户点击触发，弹窗里点「去设置」也算
        if (res.confirm) wx.openSetting({})
        return
      }
      showError(err)
    }
  },

  // 注销立即生效、不能恢复，所以确认两次：第一次说明会发生什么，第二次要输入「注销」
  async __onDeleteAccount() {
    const alone = this.data.members.length <= 1
    let content = '你的账号会被删除，你记的记录留在家里，家人照常使用。'
    if (alone) {
      content = '你的账号和这个家庭的所有数据（猫、记录、照片、提醒）都会被删除，不能恢复。'
    } else if (this.data.isOwner) {
      content = '你的账号会被删除，家庭主人转给最早加入的家人，猫和记录留给家里。'
    }
    if (!(await confirm(content, '继续注销', true))) return
    const res = await wx.showModal({
      title: '输入「注销」确认',
      editable: true,
      placeholderText: '注销',
      confirmText: '注销',
      confirmColor: theme.danger,
    })
    if (!res.confirm) return
    if ((res.content || '').trim() !== '注销') {
      wx.showToast({ title: '输入的不是「注销」，已取消', icon: 'none' })
      return
    }
    try {
      await api.deleteMe()
      setCurrentPetId(0) // 本地记的「当前的猫」已经不存在了
      await wx.showModal({ title: '账号已注销', content: '数据已经删除。继续使用会作为新用户重新开始。', showCancel: false })
      await restart()
    } catch (err) {
      showError(err)
    }
  },

  // 只在开发模式下出现：换一个模拟用户，就能在一台电脑上测试「邀请家人」
  async __onSwitchDevUser() {
    const res = await wx.showModal({
      title: '切换模拟用户',
      editable: true,
      placeholderText: '输入任意字符串，比如 dev-mom',
      content: this.data.devOpenId,
    })
    if (!res.confirm || !res.content) return
    wx.setStorageSync('devOpenId', res.content)
    try {
      await restart()
    } catch (err) {
      showError(err)
    }
  },

  // 开发模式：开发者工具里不方便从分享卡片进入，所以直接生成邀请码并复制到剪贴板
  async __onDevCreateInvite() {
    try {
      const inv = await api.createInvite()
      await wx.setClipboardData({ data: inv.token })
      wx.showModal({ title: '邀请码已复制', content: '切换到另一个模拟用户后，点「输入邀请码」粘贴即可。', showCancel: false })
    } catch (err) {
      showError(err)
    }
  },

  // 开发模式：粘贴邀请码，打开和点分享卡片一样的邀请页
  async __onDevOpenInvite() {
    const res = await wx.showModal({ title: '输入邀请码', editable: true, placeholderText: '32 位邀请码' })
    const token = (res.content || '').trim()
    if (res.confirm && token) {
      wx.navigateTo({ url: `/pages/invite/index?token=${token}` })
    }
  },

  /**
   * 分享 = 邀请家人。点「邀请家人」按钮（open-type="share"）时，微信会调用这里。
   * 返回的 promise 在 3 秒内完成时，用它的内容分享；邀请生成失败或超时，就分享默认内容（打开首页）。
   */
  onShareAppMessage() {
    const inviter = this.data.myName || '家人'
    return {
      title: '一起照顾猫咪吧',
      path: '/pages/home/index',
      promise: api.createInvite().then((inv) => ({
        title: `${inviter}邀请你一起照顾猫咪`,
        path: `/pages/invite/index?token=${inv.token}`,
      })),
    }
  },
})
