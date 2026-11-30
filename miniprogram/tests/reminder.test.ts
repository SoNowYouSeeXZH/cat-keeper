import * as assert from 'node:assert/strict'
import { describe, it, TestContext } from 'node:test'

import { Reminder } from '../src/types/api'
import { api } from '../src/utils/api'
import { today } from '../src/utils/date'
import { cancelReminder, toReminderItem } from '../src/utils/reminder'
import { ApiError } from '../src/utils/request'

const pending: Reminder = {
  id: 42,
  pet_id: 1,
  pet_name: '福仔',
  type: 'vaccine',
  title: '疫苗',
  due_on: today(),
  status: 'pending',
  source_record_id: null,
  done_record_id: null,
  created_at: '',
}

function mockCancel(t: TestContext, confirmed: boolean, failure?: ApiError) {
  const calls: number[] = []
  const toasts: string[] = []
  const modals: WechatMiniprogram.ShowModalOption[] = []
  const originalCancel = api.cancelReminder
  const originalWx = Object.getOwnPropertyDescriptor(globalThis, 'wx')
  // 测试在 Node 里运行，只模拟弹窗和取消请求，不会操作真实提醒。
  Object.defineProperty(globalThis, 'wx', {
    configurable: true,
    value: {
      showModal(options: WechatMiniprogram.ShowModalOption) {
        modals.push(options)
        options.success?.({ confirm: confirmed, cancel: !confirmed, content: '', errMsg: 'showModal:ok' })
      },
      showToast(options: WechatMiniprogram.ShowToastOption) {
        toasts.push(options.title)
      },
    },
  })
  api.cancelReminder = async (id) => {
    calls.push(id)
    if (failure) throw failure
    return { ...pending, id, status: 'cancelled' }
  }
  t.after(() => {
    api.cancelReminder = originalCancel
    if (originalWx) Object.defineProperty(globalThis, 'wx', originalWx)
    else Reflect.deleteProperty(globalThis, 'wx')
  })
  return { calls, toasts, modals }
}

describe('取消提醒', () => {
  it('选「保留提醒」时不会发送请求，也不会提示取消成功', async (t) => {
    const { calls, toasts, modals } = mockCancel(t, false)

    assert.equal(await cancelReminder(toReminderItem(pending)), false)
    assert.equal(modals[0].cancelText, '保留提醒')
    assert.equal(modals[0].confirmText, '取消提醒')
    assert.deepEqual(calls, [])
    assert.deepEqual(toasts, [])
  })

  it('确认后只取消选中的提醒，成功时通知页面刷新', async (t) => {
    const { calls, toasts } = mockCancel(t, true)

    assert.equal(await cancelReminder(toReminderItem(pending)), true)
    assert.deepEqual(calls, [pending.id])
    assert.deepEqual(toasts, ['已取消'])
  })

  it('取消接口失败时提示错误，不按成功处理', async (t) => {
    const { calls, toasts } = mockCancel(t, true, new ApiError(0, 'NETWORK', '网络不太好，稍后再试'))

    assert.equal(await cancelReminder(toReminderItem(pending)), false)
    assert.deepEqual(calls, [pending.id])
    assert.deepEqual(toasts, ['网络不太好，稍后再试'])
  })

  it('历史里的取消提醒显示「已取消」，不关联完成记录', () => {
    const item = toReminderItem({ ...pending, status: 'cancelled' })

    assert.equal(item.status, 'cancelled')
    assert.equal(item.dueText, '已取消')
    assert.equal(item.doneRecordId, 0)
  })
})
