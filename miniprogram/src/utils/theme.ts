/**
 * 主题色。样式里用 app.scss 的 CSS 变量；Canvas 画图和 wx.showModal 读不到 CSS 变量，
 * 只能在这里写具体颜色。改主题色时，这里和 app.scss 要一起改。
 */
export const theme = {
  primary: '#f07c3c',
  primaryLight: '#fde7d8',
  textSecondary: '#8a8079',
  border: '#efe6dd',
  danger: '#e5484d',
}

/** 猫咪标题色：按猫咪 ID 稳定选择，避免刷新或切换页面后颜色变化。 */
const PET_TITLE_COLORS = [
  '#7e5a46',
  '#a65353',
  '#536f87',
  '#70619a',
  '#4f7a63',
  '#9a6437',
  '#84566f',
  '#3e706c',
]

export function petTitleColor(petId: number): string {
  const index = Math.abs(Math.trunc(petId)) % PET_TITLE_COLORS.length
  return PET_TITLE_COLORS[index]
}
