import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, reactive, type App } from 'vue'
import { api, type Model } from '../api'
import { useChildRowEditor, type ChildRowProps } from './useChildRowEditor'
vi.mock('../api', async (original) => ({
  ...(await original<typeof import('../api')>()),
  api: vi.fn(),
}))
vi.mock('../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
let app: App
let host: HTMLElement
const emit = vi.fn()
function setup() {
  host = document.createElement('div')
  document.body.append(host)
  const props = reactive<ChildRowProps>({
    table: 'child',
    parent: { table: 'master', id: 3 },
    foreignKey: 'parent_id',
    model: {
      name: 'child',
      mask: 'AMDQ',
      ui: {},
      fields: [
        {
          key: 'name',
          original: 'NAME',
          label: '名称',
          physical: true,
          modifiable: true,
          mask: '1111111111',
          obtain: 'byPage',
          required: true,
        },
        {
          key: 'parent_id',
          original: 'PARENT_ID',
          label: '父表',
          physical: true,
          modifiable: true,
          mask: '1111111111',
          obtain: 'byPage',
        },
        {
          key: 'version',
          original: 'VERSION',
          label: '版本',
          physical: true,
          modifiable: false,
          mask: '0010001001',
          obtain: 'trigger',
        },
        {
          key: 'hidden',
          original: 'HIDDEN',
          label: '隐藏',
          physical: true,
          modifiable: true,
          mask: '1100111111',
          obtain: 'byPage',
        },
      ],
    } as Model,
  })
  let state!: ReturnType<typeof useChildRowEditor>
  app = createApp({
    setup() {
      state = useChildRowEditor(props, emit)
      return () => h('div')
    },
  })
  app.mount(host)
  return { state, props }
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.resetAllMocks()
})
it('reads full child under the fixed parent, guards drafts, PATCHes changed fields/version and cancels', async () => {
  const { state } = setup()
  vi.mocked(api).mockResolvedValue({
    id: 8,
    name: '完整字段',
    parent_id: 3,
    version: 4,
    _permissions: { M: true },
  })
  await state.activate(8)
  expect(api).toHaveBeenCalledWith('/data/child/8?parent_table=master&parent_id=3')
  expect(state.fields.value.map((f) => f.key)).not.toContain('hidden')
  state.form.value.name = '修改'
  expect(state.hasDirty()).toBe(true)
  await state.activate(9)
  expect(api).toHaveBeenCalledTimes(1)
  await state.save()
  expect(api).toHaveBeenLastCalledWith('/data/child/8?parent_table=master&parent_id=3', 'PATCH', {
    name: '修改',
    _version: 4,
  })
  expect(state.hasDirty()).toBe(false)
  expect(emit).toHaveBeenCalledWith('saved')
  state.form.value.name = '草稿'
  state.cancel()
  expect(state.hasDirty()).toBe(false)
  expect(state.opened.value).toBe(false)
})
it('stages existing and new rows without requests; preserves failed save input', async () => {
  const { state } = setup()
  vi.mocked(api).mockResolvedValueOnce({ id: 8, name: 'before', parent_id: 3, version: 4 })
  await state.activate(8)
  state.quickSave.value = false
  state.form.value.name = 'after'
  await state.save()
  expect(api).toHaveBeenCalledTimes(1)
  expect(emit).toHaveBeenCalledWith('updated', expect.objectContaining({ id: 8, name: 'after' }), {
    name: 'after',
    _version: 4,
  })
  await state.activate(null)
  state.form.value.name = 'new'
  await state.save()
  expect(emit).toHaveBeenCalledWith('staged', { name: 'new', parent_id: 3, hidden: null })
  state.quickSave.value = true
  state.form.value.name = 'keep'
  vi.mocked(api).mockRejectedValueOnce(new Error('保存失败'))
  await state.save()
  expect(state.form.value.name).toBe('keep')
  expect(state.error.value).toBe('保存失败')
  expect(state.hasDirty()).toBe(true)
})
it.each(['table', 'row', 'parent', 'status'])(
  'cannot write when %s denies editing',
  async (denial) => {
    const { state, props } = setup()
    vi.mocked(api).mockResolvedValueOnce({
      id: 8,
      name: 'view',
      parent_id: 3,
      _permissions: { M: denial !== 'row' },
      status: 2,
      _state_locks: denial === 'status' ? { M: '审批中的单据不能修改' } : {},
    })
    await state.activate(8)
    if (denial === 'table') props.model.mask = 'Q'
    if (denial === 'parent') props.readonly = true
    expect(state.canSave.value).toBeFalsy()
    await state.save()
    expect(api).toHaveBeenCalledTimes(1)
  },
)

it('shows reference-chain values and separators in the edit panel without uploading virtual fields', async () => {
  const { state, props } = setup()
  const base = props.model.fields[0]!
  props.model.fields.push(
    {
      ...base,
      key: 'virtual_category',
      original: 'CHILD_ID;CATEGORY_ID;NAME',
      physical: false,
      modifiable: false,
      mask: '0010111111',
    },
    {
      ...base,
      key: 'virtual_blank',
      original: '(CHILD.ID+111)',
      physical: false,
      modifiable: false,
      required: false,
      display_type: 'blank',
      mask: '1010001001',
    },
    {
      ...base,
      key: 'virtual_expression',
      original: 'UNPUBLISHED(CHILD.ID)',
      physical: false,
      modifiable: false,
    },
  )
  vi.mocked(api).mockResolvedValueOnce({
    id: 8,
    name: 'before',
    parent_id: 3,
    virtual_category: '元数据层',
  })
  await state.activate(8)
  expect(state.fields.value.map((f) => f.key)).toContain('virtual_category')
  expect(state.fields.value.map((f) => f.key)).toContain('virtual_blank')
  expect(state.fields.value.map((f) => f.key)).not.toContain('virtual_expression')
  state.form.value.name = 'after'
  await state.save()
  expect(api).toHaveBeenLastCalledWith('/data/child/8?parent_table=master&parent_id=3', 'PATCH', {
    name: 'after',
  })
})
