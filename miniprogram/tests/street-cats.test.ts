import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'

import type { PageCustom, PageData, StreetCatForm } from '../src/pages/street-cats/index.type'

type StreetPage = WechatMiniprogram.Page.Instance<PageData, PageCustom>
type StreetPageOptions = WechatMiniprogram.Page.Options<PageData, PageCustom>

const pageDir = resolve(__dirname, '../../src/pages/street-cats')
const wxml = readFileSync(resolve(pageDir, 'index.wxml'), 'utf8')
const source = readFileSync(resolve(pageDir, 'index.ts'), 'utf8')
const testDate = '2026-12-02'
const emptyForm: StreetCatForm = {
  nickname: '',
  location: '',
  date: testDate,
  description: '',
  photo: '',
}

// 读取真实页面代码并截获 Page 注册，不运行生命周期或联网请求。
// 日期是唯一需要的外部依赖；出现意外请求时直接失败，避免测试碰到云端数据。
function createPage(): StreetPage {
  const definitions: StreetPageOptions[] = []
  const compiled = transpileModule(source, {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText
  runInNewContext(compiled, {
    exports: {},
    Page(options: StreetPageOptions) {
      definitions.push(options)
    },
    require(id: string): unknown {
      if (id === '@/utils/date') return { today: () => testDate }
      if (id === '@/utils/request') {
        return { request: () => { throw new Error('关闭表单不应该发送请求') } }
      }
      if (id === '@/utils/ui' || id === '@/utils/upload') return {}
      throw new Error(`测试不支持的依赖：${id}`)
    },
  })
  const definition = definitions[0]
  assert.ok(definition?.data, '页面应注册初始数据')
  const data = JSON.parse(JSON.stringify(definition.data)) as PageData
  return {
    ...definition,
    data,
    setData(patch: Partial<PageData>) {
      Object.assign(data, patch)
    },
  } as StreetPage
}

// 按模板上真实绑定的名称调用，才能发现「方法存在，但 WXML 写错了名字」这种问题。
function tapBoundElement(page: StreetPage, className: string): void {
  const tag = wxml.match(new RegExp(`<view\\b[^>]*class="[^"]*\\b${className}\\b[^"]*"[^>]*>`))?.[0]
  assert.ok(tag, `找不到 ${className}`)
  const handlerName = tag.match(/\bcatchtap="([^"]+)"/)?.[1]
  assert.ok(handlerName, `${className} 应绑定独立的 catchtap 事件`)
  const handler: unknown = page[handlerName]
  assert.equal(typeof handler, 'function', `页面缺少 ${handlerName}，点击无法生效`)
  if (typeof handler === 'function') handler.call(page)
}

describe('街猫记录弹窗关闭', () => {
  for (const [label, className] of [
    ['右上角关闭按钮', 'page-street-cats__form-close'],
    ['弹窗外的遮罩', 'page-street-cats__form-mask'],
  ]) {
    it(`${label} 能关闭弹窗，重新打开时不保留未保存内容`, () => {
      const page = createPage()
      page.setData({
        showForm: true,
        editingId: 42,
        form: { nickname: '小橘', location: '楼下', date: '2025-01-01', description: '橘猫', photo: 'wxfile://test.jpg' },
      })

      tapBoundElement(page, className)

      assert.equal(page.data.showForm, false)
      assert.equal(page.data.editingId, null)
      // VM 中的对象原型不同，用 JSON 转成普通对象后比较表单内容。
      assert.deepEqual(JSON.parse(JSON.stringify(page.data.form)), emptyForm)
      page.__onAddTap()
      assert.equal(page.data.showForm, true)
      assert.equal(page.data.editingId, null)
      assert.deepEqual(JSON.parse(JSON.stringify(page.data.form)), emptyForm)
    })
  }
})
