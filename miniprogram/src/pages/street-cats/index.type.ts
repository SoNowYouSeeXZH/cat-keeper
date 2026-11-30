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
  showForm: boolean
  editingId: number | null
  form: StreetCatForm
  uploading: boolean
}

export interface PageCustom extends WechatMiniprogram.Page.CustomOption {
  __loadCats(): Promise<void>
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
