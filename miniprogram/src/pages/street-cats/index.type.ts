export interface StreetCat {
  id: number
  userId: number
  nickname: string
  location: string
  foundDate: string // YYYY-MM-DD
  description: string
  photo: string
  createdAt: string // ISO 8601
}

export interface StreetCatForm {
  nickname: string
  location: string
  date: string
  description: string
  photo: string
}

export interface PageData {
  cats: StreetCat[]
  total: number
  loading: boolean
  /** 成功后才允许列表或空态出现，刷新失败保留旧列表 */
  loaded: boolean
  loadError: string
  showForm: boolean
  editingId: number | null
  form: StreetCatForm
  uploading: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __loadSeq: number
  /** 销毁后不能由迟到的保存回调重新发起加载。 */
  __destroyed: boolean
  /** 每份表单的序号，防止选图的迟到回调写到另一条记录。 */
  __formSeq: number
  /** 编辑记录时原本的远程照片地址，未更换就保留，不重复压缩上传。 */
  __savedPhoto: string
  __loadCats(): Promise<void>
  __onRetry(): Promise<void>
  __onAddTap(): void
  __onCardTap(e: WechatMiniprogram.TouchEvent): void
  __onCloseForm(): void
  __onMaskTap(): void
  __onChoosePhoto(): Promise<void>
  __onRemovePhoto(): void
  __onPreviewPhoto(): void
  __onNicknameInput(e: WechatMiniprogram.Input): void
  __onLocationInput(e: WechatMiniprogram.Input): void
  __onDateChange(e: WechatMiniprogram.PickerChange): void
  __onDescInput(e: WechatMiniprogram.Input): void
  __onSave(): Promise<void>
  __uploadPhoto(tempPath: string): Promise<string>
  __onDelete(e: WechatMiniprogram.TouchEvent): Promise<void>
  __onPhotoTap(e: WechatMiniprogram.TouchEvent): void
}
