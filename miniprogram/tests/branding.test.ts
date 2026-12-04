import * as assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, it } from 'node:test'

const root = resolve(__dirname, '../..')
const appName = '我家猫的日记簿'

describe('小程序正式名称', () => {
  it('项目配置和导航标题保持统一，更名不改变应用身份', () => {
    const project = JSON.parse(readFileSync(resolve(root, 'project.config.json'), 'utf8')) as {
      appid: string; projectname: string; description: string
    }
    const app = JSON.parse(readFileSync(resolve(root, 'src/app.json'), 'utf8')) as {
      window: { navigationBarTitleText: string }
    }
    const home = JSON.parse(readFileSync(resolve(root, 'src/pages/home/index.json'), 'utf8')) as {
      navigationBarTitleText: string
    }
    const pkg = JSON.parse(readFileSync(resolve(root, 'package.json'), 'utf8')) as {
      name: string; description: string
    }
    assert.equal(project.projectname, appName)
    assert.equal(project.description, `${appName}小程序。`)
    assert.equal(app.window.navigationBarTitleText, appName)
    assert.equal(home.navigationBarTitleText, appName)
    assert.equal(pkg.description, `${appName}微信小程序`)
    assert.equal(project.appid, 'wx0344f76f48baeb7d')
    assert.equal(pkg.name, 'cat-keeper')
  })

  it('首页欢迎语和我的页介绍不再显示旧名称', () => {
    // 检查真实模板，避免配置改名了但界面仍显示旧名称。
    for (const page of ['home', 'mine']) {
      const template = readFileSync(resolve(root, `src/pages/${page}/index.wxml`), 'utf8')
      assert.ok(template.includes(appName))
      assert.equal(template.includes('喵管家'), false)
    }
  })
})
