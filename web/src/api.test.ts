import { describe, it, expect } from 'vitest'
import { defaultForm, editable, payload, visible, type Field, type Model } from './api'
const field = (extra: Partial<Field> = {}): Field => ({
  id: 1,
  key: 'name',
  original: 'NAME',
  label: '名称',
  type: 'text',
  mask: '1111111111',
  required: true,
  modifiable: true,
  obtain: 'byPage',
  default: null,
  physical: true,
  ...extra,
})
describe('元数据表单行为', () => {
  it('分别执行新增和修改的显示/编辑MASK，修改还受modifiable约束', () => {
    const f = field({ mask: '1110111111', modifiable: false })
    expect(visible(f, true)).toBe(true)
    expect(editable(f, true)).toBe(true)
    expect(editable(f, false)).toBe(false)
  })
  it('日志、生成字段和虚拟字段不进入写入载荷', () => {
    const model = {
      fields: [
        field(),
        field({ key: 'ownerid', obtain: 'operate' }),
        field({ key: 'creationdate', obtain: 'sysdate' }),
        field({ key: 'virtual_1', physical: false }),
        field({ key: 'computed', obtain: 'trigger' }),
      ],
    } as Model
    expect(payload(model, { name: '测试', ownerid: 99, virtual_1: 'SQL' }, true)).toEqual({
      name: '测试',
    })
  })
  it('新对象保留数字/选项默认值且缺失值发送null', () => {
    const model = {
      fields: [
        field({ default: 'Y' }),
        field({ key: 'orderno', type: 'number', default: 10 }),
        field({ key: 'comments' }),
      ],
    } as Model
    expect(defaultForm(model)).toEqual({ name: 'Y', orderno: 10, comments: null })
    expect(payload(model, { name: 'N' }, false)).toEqual({
      name: 'N',
      orderno: null,
      comments: null,
    })
  })
})
