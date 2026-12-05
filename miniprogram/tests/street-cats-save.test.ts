import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'
import { runInNewContext } from 'node:vm'
import { ModuleKind, ScriptTarget, transpileModule } from 'typescript'
import { ApiError } from '../src/utils/request'
import { isUploaded, uploadImage } from '../src/utils/upload'
import { isCancel } from '../src/utils/ui'
import type { PageCustom, PageData } from '../src/pages/street-cats/index.type'

type StreetPage = WechatMiniprogram.Page.Instance<PageData, PageCustom>
type Definition = WechatMiniprogram.Page.Options<PageData, PageCustom>
const pageDir = resolve(__dirname, '../../src/pages/street-cats')
const wxml = readFileSync(resolve(pageDir, 'index.wxml'), 'utf8')
const input = { nickname: ' 小橘 ', location: ' 楼下 ', date: '2026-12-05', description: ' 橘猫 ', photo: '' }

function deferred<T>() {
  let resolveTask!: (value: T) => void
  let rejectTask!: (err: unknown) => void
  const promise = new Promise<T>((resolveValue, rejectValue) => {
    resolveTask = resolveValue
    rejectTask = rejectValue
  })
  return { promise, resolve: resolveTask, reject: rejectTask }
}

interface SaveOptions {
  save?: () => Promise<unknown>
  upload?: () => Promise<string>
  choose?: () => Promise<{ tempFiles: { tempFilePath: string }[] }>
  realUpload?: typeof uploadImage
}

// 执行真实页面保存流程，API/云上传替换为内存实现，不碰云端和数据库。
function createPage(options: SaveOptions = {}) {
  let definition!: Definition
  const requests: { method: string; path: string; data: unknown }[] = []
  const uploads: { path: string; dir: string }[] = []
  const errors: unknown[] = []
  const toasts: unknown[] = []
  runInNewContext(transpileModule(readFileSync(resolve(pageDir, 'index.ts'), 'utf8'), {
    compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
  }).outputText, {
    exports: {},
    Page(value: Definition) { definition = value },
    require(id: string): unknown {
      if (id === '@/utils/date') return { today: () => input.date }
      if (id === '@/utils/request') return {
        ApiError,
        request: async (method: string, path: string, data?: unknown) => {
          requests.push({ method, path, data })
          if (method === 'GET') return { cats: [], total: 0 }
          return options.save ? options.save() : {}
        },
      }
      if (id === '@/utils/ui') return { isCancel, showError: (err: unknown) => errors.push(err) }
      if (id === '@/utils/upload') return {
        isUploaded,
        uploadImage: (path: string, dir: 'records' | 'avatars', shouldContinue?: () => boolean) => {
          uploads.push({ path, dir })
          if (options.realUpload) return options.realUpload(path, dir, shouldContinue)
          return options.upload ? options.upload() : Promise.resolve('cloud://test.uploaded.jpg')
        },
      }
      throw new Error(`不支持的测试依赖：${id}`)
    },
    wx: {
      showToast: (value: unknown) => toasts.push(value),
      chooseMedia: options.choose || (async () => ({ tempFiles: [] })),
    },
  })
  const data = JSON.parse(JSON.stringify(definition.data)) as PageData
  const page = Object.assign({}, definition, {
    data,
    setData(patch: Partial<PageData>) {
      // 模拟微信的嵌套字段更新，验证上传成功的 fileID 真正写回了表单。
      for (const [key, value] of Object.entries(patch)) {
        const parts = key.split('.')
        let target = data as unknown as Record<string, unknown>
        for (const part of parts.slice(0, -1)) target = target[part] as Record<string, unknown>
        target[parts[parts.length - 1]] = value
      }
    },
  }) as StreetPage
  page.setData({ showForm: true, form: { ...input } })
  return { page, requests, uploads, errors, toasts }
}

async function flush() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

describe('街猫保存与照片上传', () => {
  it('无照片新增和编辑提交正确字段，成功后关闭表单并刷新', async () => {
    for (const editingId of [null, 7]) {
      const { page, requests, uploads } = createPage()
      page.setData({ editingId })
      await page.__onSave()
      const save = requests.find((item) => item.method !== 'GET')
      assert.ok(save)
      assert.equal(save.method, editingId ? 'PUT' : 'POST')
      assert.equal(save.path, editingId ? '/street-cats/7' : '/street-cats')
      assert.deepEqual(JSON.parse(JSON.stringify(save.data)), {
        nickname: '小橘', location: '楼下', foundDate: input.date, description: '橘猫', photo: '',
      })
      assert.equal(uploads.length, 0)
      assert.equal(page.data.showForm, false)
      assert.equal(page.data.uploading, false)
      assert.ok(requests.some((item) => item.method === 'GET'))
    }
  })

  for (const path of ['wxfile://photo.jpg', 'http://tmp/photo.jpg', '/tmp/photo.jpg', 'https://tmp/photo.jpg']) {
    it(`临时路径 ${path} 必须上传后再提交`, async () => {
      const { page, requests, uploads } = createPage()
      page.setData({ form: { ...input, photo: path } })
      await page.__onSave()
      assert.deepEqual(uploads, [{ path, dir: 'records' }])
      assert.equal((requests.find((item) => item.method === 'POST')?.data as { photo: string }).photo, 'cloud://test.uploaded.jpg')
    })
  }

  it('编辑已有云照片不重复上传', async () => {
    const { page, uploads } = createPage()
    page.setData({ editingId: 7, form: { ...input, photo: 'cloud://test.existing.jpg' } })
    await page.__onSave()
    assert.equal(uploads.length, 0)
  })

  it('编辑未更换的旧远程照片不重传，但历史临时地址仍需上传', async () => {
    for (const photo of ['https://cdn.example.com/cat.jpg', 'http://tmp/old.jpg']) {
      const { page, uploads, requests } = createPage()
      page.setData({ cats: [{
        id: 7, userId: 1, nickname: '小橘', location: '楼下', foundDate: input.date,
        description: '', photo, createdAt: '',
      }] })
      page.__onCardTap({ currentTarget: { dataset: { id: 7 } } } as unknown as WechatMiniprogram.TouchEvent)
      await page.__onSave()
      assert.equal(uploads.length, photo.includes('cdn.example.com') ? 0 : 1)
      assert.equal((requests.find((item) => item.method === 'PUT')?.data as { photo: string }).photo,
        photo.includes('cdn.example.com') ? photo : 'cloud://test.uploaded.jpg')
    }
  })

  it('压缩期间页面关闭，不再启动云上传或提交保存', async () => {
    const compressed = deferred<{ tempFilePath: string }>()
    let cloudUploads = 0
    const exports: { uploadImage?: typeof uploadImage } = {}
    const source = readFileSync(resolve(pageDir, '../../utils/upload.ts'), 'utf8')
    runInNewContext(transpileModule(source, {
      compilerOptions: { module: ModuleKind.CommonJS, target: ScriptTarget.ES2020 },
    }).outputText, {
      exports,
      require(id: string): unknown {
        if (id === '../config') return { config: { envId: 'test-env' } }
        if (id === './request') return { ApiError }
        if (id === './ui') return {}
        throw new Error(`不支持的上传依赖：${id}`)
      },
      wx: {
        compressImage: () => compressed.promise,
        cloud: { uploadFile: async () => { cloudUploads++; return { fileID: 'cloud://test.photo' } } },
      },
    })
    assert.ok(exports.uploadImage)
    const { page, requests, errors } = createPage({ realUpload: exports.uploadImage })
    page.setData({ form: { ...input, photo: '/tmp/new.jpg' } })
    const task = page.__onSave()
    await flush()
    page.onUnload()
    compressed.resolve({ tempFilePath: '/tmp/compressed.jpg' })
    await task
    assert.equal(cloudUploads, 0)
    assert.equal(requests.length, 0)
    assert.equal(errors.length, 0)
  })

  it('业务保存失败保留已上传fileID和具体错误，重试不重复上传', async () => {
    let fails = true
    const error = new ApiError(403, 'STREET_CAT_FORBIDDEN', '只能修改自己的记录')
    const { page, uploads, errors } = createPage({ save: async () => {
      if (fails) throw error
      return {}
    } })
    page.setData({ form: { ...input, photo: '/tmp/new.jpg' } })
    await page.__onSave()
    assert.equal(page.data.showForm, true)
    assert.equal(page.data.form.photo, 'cloud://test.uploaded.jpg')
    assert.equal(page.data.uploading, false)
    assert.equal(errors[0], error)
    fails = false
    await page.__onSave()
    assert.equal(uploads.length, 1)
    assert.equal(page.data.showForm, false)
  })

  it('上传失败不发保存请求，保留表单并提示照片阶段失败', async () => {
    const { page, requests, errors } = createPage({ upload: async () => { throw { errCode: -1 } } })
    page.setData({ form: { ...input, photo: '/tmp/new.jpg' } })
    await page.__onSave()
    assert.equal(requests.length, 0)
    assert.equal(page.data.showForm, true)
    assert.equal(page.data.uploading, false)
    assert.equal((errors[0] as ApiError).code, 'PHOTO_UPLOAD_FAILED')
    assert.equal((errors[0] as ApiError).message, '照片上传失败，请稍后重试')
  })

  it('保存期间阻止重复保存、关闭、切表单和改照片，完成后正常关闭', async () => {
    const slow = deferred<unknown>()
    const { page, requests } = createPage({ save: () => slow.promise })
    const task = page.__onSave()
    await flush()
    await page.__onSave()
    page.__onCloseForm()
    page.__onAddTap()
    page.__onRemovePhoto()
    page.__onLocationInput({ detail: { value: '另一个地点' } } as WechatMiniprogram.Input)
    assert.equal(page.data.showForm, true)
    assert.equal(page.data.form.location, input.location)
    assert.equal(requests.filter((item) => item.method === 'POST').length, 1)
    slow.resolve({})
    await task
    assert.equal(page.data.showForm, false)
  })

  it('取消选图不提示错误，关闭重开后迟到照片不覆盖新表单', async () => {
    const cancelled = createPage({ choose: async () => { throw { errMsg: 'chooseMedia:fail cancel' } } })
    await cancelled.page.__onChoosePhoto()
    assert.equal(cancelled.errors.length, 0)
    const slow = deferred<{ tempFiles: { tempFilePath: string }[] }>()
    const { page } = createPage({ choose: () => slow.promise })
    const task = page.__onChoosePhoto()
    page.__onCloseForm()
    page.__onAddTap()
    slow.resolve({ tempFiles: [{ tempFilePath: '/tmp/old.jpg' }] })
    await task
    assert.equal(page.data.form.photo, '')
  })

  it('地点为空不请求，模板长度限制与数据库列对应', async () => {
    const { page, requests, toasts } = createPage()
    page.setData({ form: { ...input, location: ' ' } })
    await page.__onSave()
    assert.equal(requests.length, 0)
    assert.equal(toasts.length, 1)
    assert.match(wxml, /value="{{form.nickname}}"[\s\S]*?maxlength="50"/)
    assert.match(wxml, /value="{{form.location}}"[\s\S]*?maxlength="200"/)
  })
})
