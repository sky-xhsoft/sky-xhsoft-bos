import { describe, expect, it } from 'vitest'
import { prepareAction } from './actionFlow'
describe('动作保存和确认顺序', () => {
  it('force保存成功后才确认；保存失败不确认、不执行', async () => {
    const order: string[] = []
    const context = {
      dirty: true,
      save: async () => {
        order.push('save')
        return true
      },
      askSave: async () => {
        order.push('ask')
        return 'save'
      },
      confirm: async () => {
        order.push('confirm')
        return true
      },
    }
    expect(await prepareAction({ save: 'force', comments: '确认' }, context)).toBe(true)
    expect(order).toEqual(['save', 'confirm'])
    order.length = 0
    context.save = async () => {
      order.push('save')
      return false
    }
    expect(await prepareAction({ save: 'force', comments: '确认' }, context)).toBe(false)
    expect(order).toEqual(['save'])
  })
  it('ask取消或确认取消都不执行；直接执行不保存', async () => {
    const order: string[] = []
    const context = {
      dirty: true,
      save: async () => {
        order.push('save')
        return true
      },
      askSave: async () => 'cancel',
      confirm: async () => {
        order.push('confirm')
        return false
      },
    }
    expect(await prepareAction({ save: 'ask', comments: '确认' }, context)).toBe(false)
    expect(order).toEqual([])
    context.askSave = async () => 'discard'
    expect(await prepareAction({ save: 'ask', comments: '确认' }, context)).toBe(false)
    expect(order).toEqual(['confirm'])
  })
  it('none和未修改对象不请求保存', async () => {
    const context = {
      dirty: true,
      save: async () => {
        throw new Error('不应调用保存')
      },
      askSave: async () => {
        throw new Error('不应询问保存')
      },
      confirm: async () => true,
    }
    expect(await prepareAction({ save: 'none', comments: '' }, context)).toBe(true)
    context.dirty = false
    expect(await prepareAction({ save: 'ask', comments: '确认' }, context)).toBe(true)
  })
})
