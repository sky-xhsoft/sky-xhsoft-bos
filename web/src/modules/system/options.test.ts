import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  applyOptions,
  reloadEligible,
  resetOptions,
  signatureRequired,
  submitConfirmed,
  userOptions,
} from './options'
afterEach(() => {
  resetOptions()
  vi.restoreAllMocks()
})
describe('C 选项生效合同', () => {
  it('分钟节流与秒轮询独立，0只初次，紧急消息不受非紧急节流', () => {
    expect(reloadEligible(undefined, 1000, 0)).toBe(true)
    expect(reloadEligible(0, 59000, 1)).toBe(false)
    expect(reloadEligible(0, 60000, 1)).toBe(true)
    expect(reloadEligible(0, 999999, 0)).toBe(false)
    expect(reloadEligible(0, 1000, 20, true)).toBe(true)
  })
  it('提交取消不执行，关闭确认开关后直接受理；出纳选项可被消费者读取', () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    applyOptions({ definitions: [], values: { WARN_ON_SUBMIT: 'Y' }, sources: {}, version: 1 })
    expect(submitConfirmed('提交？')).toBe(false)
    expect(confirm).toHaveBeenCalledOnce()
    applyOptions({
      definitions: [],
      values: { WARN_ON_SUBMIT: 'N', LOCAL_CASHIER_SIGN: 'N' },
      sources: {},
      version: 2,
    })
    expect(submitConfirmed('提交？')).toBe(true)
    expect(confirm).toHaveBeenCalledOnce()
    expect(signatureRequired()).toBe(false)
    expect(userOptions.version).toBe(2)
  })
})
