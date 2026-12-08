/* eslint vue/one-component-per-file: "off" -- Mount the copy flow with lightweight toolbar and modal fixtures. */
import { createApp, defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import DataPage from '../../views/DataPage.vue'
import { api } from '../../api'
import type { useObjectEditor } from '../../composables/useObjectEditor'

let editor: ReturnType<typeof useObjectEditor>
vi.mock('../../composables/useObjectEditor', async (original) => {
  const real = await original<typeof import('../../composables/useObjectEditor')>()
  return { useObjectEditor: () => (editor = real.useObjectEditor()) }
})
vi.mock('../../views/dataSources', () => ({
  dataApi: vi.fn(async (path: string) => {
    const model = { name: 'child', mask: 'AMQ', fields: [], tabs: [], layouts: [] }
    return path.startsWith('/meta/') ? model : { model, record: { id: 7 } }
  }),
}))
vi.mock('../../api', async (original) => ({
  ...(await original<typeof import('../../api')>()),
  api: vi.fn(),
}))
vi.mock('../../components/common/messages', () => ({ Message: { success: vi.fn() } }))
vi.mock('../../components/list/DataTable.vue', () => ({ default: { render: () => null } }))
vi.mock('../../components/object/RecordDialogBody.vue', () => ({ default: { render: () => null } }))
vi.mock('../../components/object/ObjectToolbar.vue', () => ({
  default: defineComponent({
    emits: ['copy', 'save'],
    setup(_, { emit }) {
      return () =>
        h(
          'div',
          (['copy', 'save'] as const).map((action) =>
            h('button', { class: action, onClick: () => emit(action) }),
          ),
        )
    },
  }),
}))

it('明细对象复制计划、新增表单、来源记录和保存后的记录沿用同一父记录', async () => {
  const parent = { table: 'master', id: 13 }
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.endsWith('/plans/copy')) return { id: 'copy', rows: [{ draft: {} }] }
    if (path.endsWith('/execute')) return { rows: [{ id: '8', success: true }] }
    return {}
  })
  const host = document.createElement('div')
  const app = createApp(DataPage, { table: 'child', label: '明细' })
  const pass = defineComponent({
    setup:
      (_, { slots }) =>
      () =>
        h('div', slots.default?.()),
  })
  for (const tag of ['a-modal', 'a-tag', 'a-checkbox', 'a-link', 'a-button', 'a-spin']) {
    app.component(tag, pass)
  }
  app.mount(host)
  try {
    await editor.open('child', 7, parent)
    await nextTick()
    const copy = async () => {
      host.querySelector<HTMLButtonElement>('button.copy')!.click()
      await vi.waitFor(() => expect(host.textContent).toContain('打开来源记录'))
      expect(editor.current.value).toEqual({ table: 'child', id: null, parent })
      expect(api).toHaveBeenCalledWith('/a/lists/child/plans/copy', 'POST', {
        query: { ids: ['7'], parent: { table: 'master', id: '13' } },
      })
    }
    await copy()
    editor.dirty.value = false
    const link = [...host.querySelectorAll<HTMLElement>('.copy-heading div')].find(
      (el) => el.textContent === '打开来源记录',
    )
    link!.click()
    await vi.waitFor(() => expect(editor.current.value).toEqual({ table: 'child', id: 7, parent }))
    await copy()
    host.querySelector<HTMLButtonElement>('button.save')!.click()
    await vi.waitFor(() => expect(editor.current.value).toEqual({ table: 'child', id: 8, parent }))
  } finally {
    app.unmount()
  }
})
