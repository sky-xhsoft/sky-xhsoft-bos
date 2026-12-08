/* eslint-disable vue/one-component-per-file -- Lightweight rendering host for the real DataPage close handler. */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App, onMounted, onUnmounted } from 'vue'
import { Modal } from '@arco-design/web-vue'
import type { Model } from '../api'
import type { ObjectScreen } from '../api/screens'
import type { useObjectEditor } from '../composables/useObjectEditor'
import { dataApi } from './dataSources'
import { Message } from '../components/common/messages'
import DataPage from './DataPage.vue'
import { useExtensionContext } from './extensionContext'
const state = vi.hoisted(() => ({
  editor: undefined as ReturnType<typeof useObjectEditor> | undefined,
  childDirty: false,
  childSaving: false,
  singleDirty: false,
  singleValid: true,
  singleSave: vi.fn(async () => true),
  fieldsMounted: vi.fn(),
  fieldsUnmounted: vi.fn(),
  childrenMounted: vi.fn(),
  childrenUnmounted: vi.fn(),
  fieldSlot: vi.fn(),
  extensionEditor: undefined as ReturnType<typeof useObjectEditor> | undefined,
}))
vi.mock('./extensions', () => ({ resolveExtension: () => undefined }))
vi.mock('./dataSources', () => ({ dataApi: vi.fn() }))
vi.mock('../api', async (original) => ({
  ...(await original<typeof import('../api')>()),
  api: vi.fn(async () => ({ total: 0 })),
}))
vi.mock('../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
vi.mock('@arco-design/web-vue', async (original) => ({
  ...(await original<typeof import('@arco-design/web-vue')>()),
  Modal: { confirm: vi.fn() },
}))
vi.mock('../composables/useObjectEditor', async (original) => {
  const { useObjectEditor } = await original<typeof import('../composables/useObjectEditor')>()
  return { useObjectEditor: () => (state.editor = useObjectEditor()) }
})
vi.mock('../modules/catalog/ActionBar.vue', () => ({ default: { render: () => null } }))
vi.mock('../components/object/ObjectLogs.vue', () => ({ default: { render: () => null } }))
vi.mock('../components/object/ObjectForm.vue', () => ({
  default: defineComponent({
    props: { readonly: Boolean },
    setup(props) {
      onMounted(state.fieldsMounted)
      onUnmounted(state.fieldsUnmounted)
      return () => h('div', { class: 'test-fields', 'data-readonly': props.readonly })
    },
  }),
}))
vi.mock('../components/list/DataTable.vue', () => ({
  default: defineComponent({
    setup(_, { expose }) {
      expose({ reload: vi.fn(), hasDirty: () => false, rows: [], start: 0, total: 0 })
      return () => null
    },
  }),
}))
vi.mock('../components/object/ObjectChildTabs.vue', async () => {
  const { useCloseGuard } = await import('../components/common/closeScope')
  return {
    default: defineComponent({
      props: { tabs: { type: Array, required: true } },
      setup(props, { expose }) {
        onMounted(state.childrenMounted)
        onUnmounted(state.childrenUnmounted)
        expose({
          hasDirty: () => state.childDirty || state.singleDirty,
          hasListDirty: () => state.childDirty,
          validateObjects: async () => !props.tabs.length || state.singleValid,
          saveObjects: async () => !props.tabs.length || state.singleSave(),
        })
        useCloseGuard(
          () => state.childDirty,
          () => state.childSaving,
        )
        return () => h('div', { class: 'test-children' })
      },
    }),
  }
})
const model: Model = {
  id: 1,
  name: 'master',
  label: '父表',
  mask: 'AMDQ',
  default_layout: 1,
  layouts: [],
  fields: [
    {
      id: 11,
      key: 'name',
      original: 'NAME',
      label: '名称',
      type: 'text',
      required: false,
      default: null,
      physical: true,
      modifiable: true,
      mask: '1111111111',
      obtain: 'byPage',
    },
  ],
  tabs: [{ table: 'child', label: '子表', foreign_key: 'master_id', display_mode: 'I' }],
}
let app: App, host: HTMLElement
const flush = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}
const SlotProbe = defineComponent({
  setup() {
    state.extensionEditor = useExtensionContext().editor
    return () => h('span', { class: 'custom-fields' }, '自定义字段')
  },
})
function setup(customFields: boolean | 'empty' = false) {
  vi.mocked(dataApi).mockImplementation(async (path) =>
    structuredClone(path.startsWith('/meta/') ? model : { id: 1, name: '已保存' }),
  )
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(
      DataPage,
      { table: 'master', label: '父表' },
      {
        ...(customFields
          ? {
              'object-fields': (props: object) => {
                state.fieldSlot(props)
                return customFields === 'empty' ? [] : h(SlotProbe)
              },
            }
          : {}),
        'object-toolbar': (props: { close: () => void; save: () => void }) => [
          h('button', { class: 'close', onClick: props.close }, '关闭'),
          h('button', { class: 'save', onClick: props.save }, '保存'),
        ],
      },
    ),
  )
  const passthrough = defineComponent({
    setup(_, { slots }) {
      return () => h('div', [slots.title?.(), slots.default?.(), slots.footer?.()])
    },
  })
  for (const name of ['a-modal', 'a-tag', 'a-alert', 'a-button', 'a-spin'])
    app.component(name, passthrough)
  app.mount(host)
  return state.editor!
}
function close() {
  host.querySelector<HTMLButtonElement>('.close')!.click()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  state.childDirty = false
  state.childSaving = false
  state.singleDirty = false
  state.singleValid = true
  state.singleSave.mockReset().mockResolvedValue(true)
  vi.clearAllMocks()
})
it('closes immediately after a completed save with unchanged child tables', async () => {
  const editor = setup()
  await editor.open('master', 1)
  await flush()
  editor.form.value.name = '保存后的名称'
  editor.dirty.value = true
  await editor.save()
  expect(dataApi).toHaveBeenCalledWith('/data/master/1', 'PATCH', { name: '保存后的名称' })
  await flush()
  close()
  expect(editor.current.value).toBeUndefined()
  expect(Modal.confirm).not.toHaveBeenCalled()
})
it.each(['success', 'failure'] as const)(
  'closes during the post-save reload and ignores its late %s',
  async (outcome) => {
    const editor = setup()
    await editor.open('master', null)
    await flush()
    const reload = deferred<{ id: number; name: string }>()
    vi.mocked(dataApi).mockImplementation(async (path, method) => {
      if (method === 'POST') return { id: 1 } as never
      if (path.startsWith('/meta/')) return structuredClone(model) as never
      return reload.promise as never
    })
    const saving = editor.save()
    await flush()
    expect(editor.loading.value).toBe(true)
    expect(editor.saving.value).toBe(false)
    // A second save cannot write the previous form while the record reloads.
    expect(await editor.save()).toBe(false)
    close()
    expect(editor.current.value).toBeUndefined()
    if (outcome === 'success') reload.resolve({ id: 1, name: '迟到数据' })
    else reload.reject(new Error('迟到错误'))
    await saving
    await flush()
    expect(editor.current.value).toBeUndefined()
    expect(editor.form.value.name).not.toBe('迟到数据')
    expect(editor.error.value).toBe('')
    expect(Modal.confirm).not.toHaveBeenCalled()
    expect(host.querySelector('.close')).toBeNull()
  },
)
it('protects real child drafts and reports a child write in progress', async () => {
  const editor = setup()
  await editor.open('master', 1)
  await flush()
  state.childSaving = true
  close()
  expect(editor.current.value?.id).toBe(1)
  expect(Message.warning).toHaveBeenCalledWith('正在处理操作，请稍后再关闭')
  state.childSaving = false
  state.childDirty = true
  close()
  expect(editor.current.value?.id).toBe(1)
  expect(Modal.confirm).toHaveBeenCalledOnce()
  const confirm = vi.mocked(Modal.confirm).mock.calls[0]![0]
  confirm.onCancel!()
  expect(editor.current.value?.id).toBe(1)
  await confirm.onOk!()
  expect(editor.current.value).toBeUndefined()
})
it('does not let a closed or older read overwrite a newly opened record or its loading state', async () => {
  const editor = setup()
  const old = deferred<ObjectScreen>()
  const recent = deferred<ObjectScreen>()
  vi.mocked(dataApi).mockImplementation(
    (path) => (path.startsWith('/data/old/') ? old.promise : recent.promise) as never,
  )
  const first = editor.open('old', 1)
  await flush()
  close()
  const second = editor.open('recent', 2)
  old.resolve({ model: { ...model, label: '旧对象' }, record: { id: 1 } })
  await first
  expect(editor.loading.value).toBe(true)
  expect(editor.current.value?.table).toBe('recent')
  editor.back()
  recent.resolve({ model, record: { id: 2 } })
  await second
  expect(editor.model.value).toBeUndefined()
  expect(editor.current.value).toBeUndefined()
})
it('returns to the parent during child loading and ignores the child response', async () => {
  const editor = setup()
  await editor.open('master', 1)
  const child = deferred<ObjectScreen>()
  vi.mocked(dataApi).mockImplementation(async (path) => {
    if (path.startsWith('/data/child/')) return child.promise as never
    return structuredClone(path.startsWith('/meta/') ? model : { id: 1 }) as never
  })
  const opening = editor.open('child', 2, { table: 'master', id: 1 }, true)
  await flush()
  close()
  await flush()
  child.resolve({ model: { ...model, name: 'child' }, record: { id: 2 } })
  await opening
  expect(editor.current.value).toMatchObject({ table: 'master', id: 1 })
  expect(editor.model.value?.name).toBe('master')
  expect(editor.loading.value).toBe(false)
})

it('gives feedback when closing during the parent write, then allows closing during its reload', async () => {
  const editor = setup()
  await editor.open('master', 1)
  await flush()
  editor.form.value.name = '修改'
  const write = deferred<{ id: number }>()
  vi.mocked(dataApi).mockImplementation(async (path, method) => {
    if (method === 'PATCH') return write.promise as never
    return structuredClone(path.startsWith('/meta/') ? model : { id: 1 }) as never
  })
  const saving = editor.save()
  await flush()
  close()
  expect(editor.current.value?.id).toBe(1)
  expect(Message.warning).toHaveBeenCalledWith('正在处理操作，请稍后再关闭')
  write.resolve({ id: 1 })
  await saving
  close()
  expect(editor.current.value).toBeUndefined()
})

it('applies read-only record permissions before rendering the atomic screen response', async () => {
  const editor = setup()
  const row = deferred<ObjectScreen>()
  vi.mocked(dataApi).mockImplementation(
    async (path) => (path.startsWith('/meta/') ? structuredClone(model) : row.promise) as never,
  )
  const opening = editor.open('master', 1)
  await flush()
  expect(editor.groups.value).toEqual([])
  row.resolve({
    model: structuredClone(model),
    record: { id: 1, _permissions: { M: false, D: false, V: true } },
  })
  await opening
  expect(editor.groups.value[0]!.fields[0]!.modifiable).toBe(false)
  expect(editor.model.value?.mask).not.toContain('M')
  expect(editor.model.value?.mask).not.toContain('D')
})

it('validates one-to-one drafts before writing and saves the master before the child', async () => {
  const editor = setup()
  await editor.open('master', 1)
  await flush()
  editor.form.value.name = '主表变更'
  editor.dirty.value = true
  state.singleDirty = true
  state.singleValid = false
  host.querySelector<HTMLButtonElement>('.save')!.click()
  await flush()
  expect(dataApi).not.toHaveBeenCalledWith('/data/master/1', 'PATCH', expect.anything())
  expect(state.singleSave).not.toHaveBeenCalled()
  state.singleValid = true
  const order: string[] = []
  vi.mocked(dataApi).mockImplementation(async (path, method) => {
    if (method === 'PATCH') {
      order.push('master')
      return { id: 1 } as never
    }
    return structuredClone(path.startsWith('/meta/') ? model : { id: 1, name: '主表变更' }) as never
  })
  state.singleSave.mockImplementation(async () => {
    order.push('child')
    state.singleDirty = false
    return true
  })
  host.querySelector<HTMLButtonElement>('.save')!.click()
  await vi.waitFor(() => expect(editor.saving.value).toBe(false))
  await flush()
  expect(order).toEqual(['master', 'child'])
  expect(editor.dirty.value).toBe(false)
})
it('keeps one-to-one drafts mounted after the master succeeds and the child fails; retry skips the saved master', async () => {
  const editor = setup()
  await editor.open('master', 1)
  await flush()
  const child = host.querySelector('.object-fields-area .test-children')!
  expect(child).not.toBeNull()
  editor.form.value.name = '主表已保存'
  editor.dirty.value = true
  state.singleDirty = true
  state.singleSave.mockResolvedValue(false)
  vi.mocked(dataApi).mockImplementation(
    async (path, method) =>
      (method === 'PATCH'
        ? { id: 1 }
        : structuredClone(
            path.startsWith('/meta/') ? model : { id: 1, name: '主表已保存', version: 2 },
          )) as never,
  )
  host.querySelector<HTMLButtonElement>('.save')!.click()
  await vi.waitFor(() => expect(editor.error.value).toContain('主对象已保存'))
  expect(editor.current.value?.id).toBe(1)
  expect(host.querySelector('.object-fields-area .test-children')).toBe(child)
  expect(state.childrenUnmounted).not.toHaveBeenCalled()
  expect(state.singleDirty).toBe(true)
  expect(editor.dirty.value).toBe(false)
  expect(editor.loading.value).toBe(false)
  expect(editor.form.value.version).toBe(2)
  close()
  expect(Modal.confirm).toHaveBeenCalledOnce()
  state.singleSave.mockImplementation(async () => {
    state.singleDirty = false
    return true
  })
  host.querySelector<HTMLButtonElement>('.save')!.click()
  await vi.waitFor(() => expect(state.singleSave).toHaveBeenCalledTimes(2))
  expect(vi.mocked(dataApi).mock.calls.filter(([, method]) => method === 'PATCH')).toHaveLength(1)
})

it('keeps the fields instance and draft across fields/logs/child sections and permission refresh', async () => {
  const editor = setup()
  await editor.open('master', 1)
  await flush()
  const fields = host.querySelector('.test-fields')!
  expect(fields).not.toBeNull()
  expect(state.fieldsMounted).toHaveBeenCalledOnce()
  editor.form.value.name = '留存草稿'
  editor.dirty.value = true
  const logTab = [...host.querySelectorAll<HTMLButtonElement>('.object-sections button')].find(
    (el) => el.textContent?.includes('操作日志'),
  )!
  logTab.click()
  await flush()
  expect((host.querySelector('.object-fields-area') as HTMLElement).style.display).toBe('none')
  expect(host.querySelector('.test-fields')).toBe(fields)
  expect(editor.form.value.name).toBe('留存草稿')
  expect(state.fieldsUnmounted).not.toHaveBeenCalled()
  host.querySelector<HTMLButtonElement>('.object-sections button')!.click()
  await flush()
  expect((host.querySelector('.object-fields-area') as HTMLElement).style.display).not.toBe('none')
  editor.model.value!.mask = 'Q'
  await flush()
  expect(host.querySelector('.test-fields')?.getAttribute('data-readonly')).toBe('true')
  expect(host.querySelector('.test-fields')).toBe(fields)
  editor.loading.value = true
  await flush()
  const area = host.querySelector<HTMLFieldSetElement>('.object-fields-area')!
  expect(area.disabled).toBe(true)
  expect(area.hasAttribute('inert')).toBe(true)
  expect(host.querySelector('.test-fields')).toBe(fields)
})

it('preserves the public field slot callbacks and extension editor context', async () => {
  const editor = setup(true)
  await editor.open('master', 1)
  await flush()
  expect(host.querySelector('.custom-fields')).not.toBeNull()
  expect(host.querySelector('.test-fields')).toBeNull()
  expect(state.extensionEditor).toBe(editor)
  const props = state.fieldSlot.mock.lastCall![0] as {
    current: { table: string; id: number }
    model: Model
    form: Record<string, unknown>
    readonly: boolean
    columns: number
    isNew: boolean
    dirty: boolean
    update: (form: Record<string, unknown>) => void
    markDirty: () => void
    save: () => Promise<boolean>
    open: (...args: unknown[]) => unknown
  }
  expect(props.current).toEqual({ table: 'master', id: 1, parent: undefined })
  expect(props.model).toBe(editor.model.value)
  expect(props.form).toBe(editor.form.value)
  expect(props.readonly).toBe(false)
  expect(props.columns).toBe(4)
  expect(props.isNew).toBe(false)
  expect(typeof props.save).toBe('function')
  expect(typeof props.open).toBe('function')
  props.update({ id: 1, name: '插槽更新' })
  props.markDirty()
  await flush()
  expect(editor.form.value.name).toBe('插槽更新')
  expect(editor.dirty.value).toBe(true)
})

it('keeps the default form fallback when a supplied public field slot renders no content', async () => {
  const editor = setup('empty')
  await editor.open('master', 1)
  await flush()
  expect(state.fieldSlot).toHaveBeenCalled()
  expect(host.querySelector('.custom-fields')).toBeNull()
  expect(host.querySelector('.test-fields')).not.toBeNull()
})
