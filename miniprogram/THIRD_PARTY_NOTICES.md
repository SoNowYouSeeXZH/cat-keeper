# 第三方素材许可声明

小程序里用到的第三方图标、插图和字体来自下面的开源项目，具体许可证以各项目说明为准；项目自绘素材另行列出。
这个文件放在 `miniprogram/` 下、不在 `src/` 里，不会被打包上传，只作为仓库里的记录。

以前的底部 tab 用过 Tabler Icons、记录类型图标用过 Fluent Emoji 的 3D 图片，2026-11-29 换成了 Phosphor Icons，那些文件已经删掉。

| 素材 | 用在哪里 | 文件 |
|---|---|---|
| [Phosphor Icons](https://phosphoricons.com) 2.1.1（npm 包 `@phosphor-icons/core`） | 记录类型图标、「小发现」的爪印、生日的蛋糕：双色（duotone）风格，颜色写进 SVG，和 `app.scss` 里每种记录类型的颜色一致。底部 tab 图标：house、clipboard-text、user，未选中用线性（regular）、选中用实心（fill），用 resvg 渲染成 81×81 PNG（tabBar 只支持 PNG/JPG） | `src/assets/icons/*.svg`、`src/assets/tabbar/*.png` |
| [Microsoft Fluent Emoji](https://github.com/microsoft/fluentui-emoji) 3D 风格，通过 [@lobehub/fluent-emoji-3d](https://github.com/lobehub/fluent-emoji) 1.1.0 获取 | 默认的猫头头像、空状态插图（从 256px webp 转成 160px PNG） | `src/assets/emoji/*.png` |
| 项目自绘主题图标（非第三方素材） | 提醒列表空态、提醒完成和取消状态；暖灰描边、淡杏色底与橙色细节 | `src/assets/icons/reminder-*.svg` |
| 项目自绘街猫导航图标（非第三方素材） | 底部「街猫」：暖灰轮廓／橙色实心猫头，81×81 透明 PNG，不复用首页房子 | `src/assets/tabbar/street-cats*.png`；绘制源文件 `render-street-cat-icon.swift` |
| [猫啃珠圆体](https://fonts.zeoseven.com/items/88)（MaokenZhuyuanTi） | 页面标题和关键按钮使用的卡通圆润字体，通过 `wx.loadFontFace` 动态加载；加载失败时回退系统字体 | `src/app.ts`、`src/app.scss` |

---

## Phosphor Icons

MIT License

Copyright (c) 2023 Phosphor Icons

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

---

## Microsoft Fluent Emoji

MIT License

Copyright (c) Microsoft Corporation.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

---

## @lobehub/fluent-emoji-3d

把 Microsoft Fluent Emoji 的 3D 图片打包成 npm 包，MIT 许可证，Copyright © 2023 LobeHub。
许可证原文：https://github.com/lobehub/fluent-emoji/blob/master/LICENSE

---

## 猫啃珠圆体

字体来自 [猫啃珠圆体](https://fonts.zeoseven.com/items/88)，当前通过 [jsDelivr 的官方字体包](https://www.jsdelivr.com/package/npm/@fontpkg/maoken-zhuyuan-ti) 加载完整的 `猫啃珠圆体 MaokenZhuyuanTi.ttf`，避免字符子集缺字后回退系统字体。

字体使用 [SIL Open Font License 1.1](https://openfontlicense.org/open-font-license-official-text/) 授权。字体通过微信小程序 `wx.loadFontFace` 加载，具体调用位置见 `src/app.ts`。jsDelivr 返回跨域响应。
