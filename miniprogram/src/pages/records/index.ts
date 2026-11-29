import { HealthRecord, Pet, RecordType } from '../../types/api'
import { TapEvent } from '../../types/events'
import { api } from '../../utils/api'
import { refreshBadges } from '../../utils/badge'
import { dateBlock, monthLabel } from '../../utils/date'
import { centsToYuan, gramsToKg, RECORD_TYPES, typeIcon, typeLabel } from '../../utils/format'
import { openRecordActions } from '../../utils/record'
import { getCurrentPetId, hintLearned, markHintLearned, pickCurrentPet, setCurrentPetId, showError } from '../../utils/ui'
import { displayImages } from '../../utils/upload'
import { PageCustom, PageData, RecordGroup, RecordItem } from './index.type'

const PAGE_SIZE = 20
// 后端一次最多返回 50 条（server/internal/service/record.go 的 maxPageSize）
const MAX_PAGE_SIZE = 50

// 筛选条最前面的「全部」，后面再接上所有记录类型。
// 用 concat 拼接，不用数组展开 [a, ...b]：开发者工具的增强编译会把展开编译成 _to_consumable_array，
// 它依赖的 _array_without_holes 没被打包进来，页面一打开就报错（见 README「本地开发遇到过的问题」）
const FILTER_ALL: PageData['filters'] = [{ value: '', label: '全部' }]

/** 把接口返回的记录转成时间线上展示用的数据 */
function toItem(r: HealthRecord): RecordItem {
  const extra: string[] = []
  if (r.weight_grams !== null) extra.push(`${gramsToKg(r.weight_grams)}kg`)
  if (r.cost_cents !== null) extra.push(`¥${centsToYuan(r.cost_cents)}`)
  if (r.hospital) extra.push(r.hospital)
  return {
    id: r.id,
    type: r.type,
    icon: typeIcon(r.type),
    title: r.title || typeLabel(r.type),
    month: monthLabel(r.occurred_on),
    dayText: `${dateBlock(r.occurred_on).day}日`,
    extra: extra.join(' · '),
    thumb: r.photos[0] || '',
    photoCount: r.photos.length,
  }
}

/**
 * 接口返回的一页记录转成时间线上的条目。缩略图先下载成本地文件再显示：iPhone 上直接显示不了 http 的图片（见 displayImage）
 */
async function toItems(records: HealthRecord[]): Promise<RecordItem[]> {
  const items = records.map(toItem)
  const thumbs = await displayImages(items.map((item) => item.thumb))
  items.forEach((item, i) => {
    item.thumb = thumbs[i] // items 是刚 map 出来的新对象，直接改不影响别的地方
  })
  return items
}

/**
 * 把新加载的一页记录接到已有分组后面。记录本来就按日期倒序，
 * 所以只需要看最后一组：同一个月就接进去，否则新开一组。
 * 先复制一份再改，不直接修改 this.data 里的数组（直接改不会触发页面更新，容易出错）。
 */
function appendToGroups(groups: RecordGroup[], items: RecordItem[]): RecordGroup[] {
  const result = groups.map((g) => ({ month: g.month, items: g.items.slice() }))
  items.forEach((item) => {
    const last = result[result.length - 1]
    if (last && last.month === item.month) {
      last.items.push(item)
    } else {
      result.push({ month: item.month, items: [item] })
    }
  })
  return result
}

Page<PageData, PageCustom>({
  data: {
    pets: [],
    currentPet: null,
    filterType: '',
    filters: FILTER_ALL.concat(RECORD_TYPES),
    groups: [],
    total: 0,
    cursor: '',
    loading: false,
    finished: false,
    loaded: false,
    recordHint: false,
  },

  // 只在逻辑里用、不参与渲染，所以挂在页面实例上，不放进 data
  __seq: 0,

  // tab 页切回来时也要刷新：可能刚在别的页面加了记录，或者切换了当前的猫
  onShow() {
    this.__init()
    refreshBadges() // 角标只能在 tab 页里设置，所以三个 tab 页显示时都刷新一次
  },

  // 下拉刷新和切回来一样，猫咪列表也重新查一次
  onPullDownRefresh() {
    this.__init().then(() => wx.stopPullDownRefresh())
  },

  // 滚动到底部时加载下一页
  onReachBottom() {
    this.__loadMore()
  },

  async __init() {
    try {
      const pets = await api.listPets()
      // 先读出上次选中的猫：它不在列表里时，pickCurrentPet 会把它改成第一只
      const savedId = getCurrentPetId()
      let current = pickCurrentPet(pets)
      // 当前的猫可能已经归档（从归档猫的档案页点「查看全部记录」进来），列表里没有，单独查一次
      if (savedId && (!current || current.id !== savedId)) {
        const archived = await api.getPet(savedId).catch(() => null)
        if (archived) {
          current = archived
          setCurrentPetId(archived.id)
        }
      }
      // 还是同一只猫就在后台刷新；换了猫（包括第一次进来）才清空列表
      const prev = this.data.currentPet
      const samePet = prev !== null && current !== null && prev.id === current.id
      // 首页「最近记录」里长按过，这里的提示也不再显示：两处是同一种长按
      this.setData({ pets, currentPet: current, recordHint: !hintLearned('record') })
      await this.__reload(!samePet)
    } catch (err) {
      showError(err)
    }
  },

  /**
   * 重新加载第一页。
   * clear 为 false 是后台刷新（切回这个页面、下拉刷新）：请求期间旧列表照常显示，数据回来后一次性替换。
   * 不能先清空再加载：中间会闪一下「还没有记录」，缩略图要重新加载，列表变短后滚动位置也会跳。
   * clear 为 true 用在换了猫或筛选条件时：旧列表已经不对了，清空后显示「加载中…」。
   */
  async __reload(clear: boolean) {
    const seq = ++this.__seq
    const pet = this.data.currentPet
    if (!pet) {
      this.setData({ groups: [], total: 0, cursor: '', finished: false, loading: false, loaded: true })
      return
    }
    if (clear) {
      this.setData({ groups: [], total: 0, cursor: '', finished: false, loading: true, loaded: false })
    }
    try {
      const page = await api.listRecords(pet.id, {
        type: this.data.filterType || undefined,
        // 加载和现在一样多的条数（清空后是一页），后台刷新后列表不会变短
        limit: Math.min(Math.max(this.data.total, PAGE_SIZE), MAX_PAGE_SIZE),
      })
      const items = await toItems(page.items)
      if (seq !== this.__seq) return // 请求期间又开始了新的加载，以新的为准
      this.setData({
        groups: appendToGroups([], items),
        total: page.items.length,
        cursor: page.next_cursor,
        finished: page.next_cursor === '',
        loading: false,
        loaded: true,
      })
    } catch (err) {
      if (seq !== this.__seq) return
      this.setData({ loading: false })
      showError(err)
    }
  },

  async __loadMore() {
    const pet = this.data.currentPet
    const cursor = this.data.cursor
    // cursor 为空：列表还没加载出来、刚被清空，或者已经到底了，都没有下一页可加载
    if (!pet || this.data.loading || !cursor) return
    const seq = this.__seq
    this.setData({ loading: true })
    try {
      const page = await api.listRecords(pet.id, {
        type: this.data.filterType || undefined,
        cursor,
        limit: PAGE_SIZE,
      })
      const items = await toItems(page.items)
      // 请求期间列表重新加载过、末尾也变了，这一页接不到新列表后面，丢掉。
      // 不用改 loading：重新加载完成时已经改过了，之后可能又有新的下一页请求在进行
      if (seq !== this.__seq || cursor !== this.data.cursor) return
      this.setData({
        groups: appendToGroups(this.data.groups, items),
        total: this.data.total + page.items.length,
        cursor: page.next_cursor,
        finished: page.next_cursor === '',
        loading: false,
      })
    } catch (err) {
      if (seq !== this.__seq || cursor !== this.data.cursor) return
      this.setData({ loading: false })
      showError(err)
    }
  },

  __onPetTap(e: TapEvent<{ id: number }>) {
    const pet = this.data.pets.find((p: Pet) => p.id === e.currentTarget.dataset.id)
    if (!pet || (this.data.currentPet && this.data.currentPet.id === pet.id)) return
    setCurrentPetId(pet.id)
    this.setData({ currentPet: pet })
    this.__reload(true)
  },

  __onFilterTap(e: TapEvent<{ value: RecordType | '' }>) {
    if (e.currentTarget.dataset.value === this.data.filterType) return
    this.setData({ filterType: e.currentTarget.dataset.value })
    this.__reload(true)
  },

  __onItemTap(e: TapEvent<{ id: number }>) {
    wx.navigateTo({ url: `/pages/record-detail/index?id=${e.currentTarget.dataset.id}` })
  },

  // 长按一条记录：编辑或删除，不用先点进详情页。删掉后后台刷新列表
  async __onItemLongPress(e: TapEvent<{ id: number }>) {
    markHintLearned('record')
    this.setData({ recordHint: false })
    if (await openRecordActions(e.currentTarget.dataset.id)) this.__reload(false)
  },

  __onAdd() {
    const pet = this.data.currentPet
    if (pet) wx.navigateTo({ url: `/pages/record-edit/index?petId=${pet.id}` })
  },

  __onAddPet() {
    wx.navigateTo({ url: '/pages/pet-edit/index' })
  },
})
