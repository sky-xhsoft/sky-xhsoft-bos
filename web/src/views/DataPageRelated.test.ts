/* eslint-disable vue/one-component-per-file -- Lightweight hosts for the real DataPage effect-11 handling. */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App } from 'vue'
import type { Model } from '../api'
import type { useObjectEditor } from '../composables/useObjectEditor'
import type { RelatedTarget } from '../modules/catalog/relatedTarget'
import { dataApi } from './dataSources'
import DataPage from './DataPage.vue'
const state = vi.hoisted(() => ({
  editor: undefined as ReturnType<typeof useObjectEditor> | undefined,
  tables: [] as { table: string; initialFilter?: Record<string, string> }[],
  emitList: undefined as ((target: RelatedTarget) => void) | undefined,
  emitObject: undefined as ((target: RelatedTarget) => void) | undefined,
}))
vi.mock('./extensions', () => ({ resolveExtension: () => undefined }))
vi.mock('./dataSources', () => ({ dataApi: vi.fn() }))
vi.mock('../api', async (original) => ({
  ...(await original<typeof import('../api')>()),
  api: vi.fn(async () => ({ total: 0 })),
}))
vi.mock('../composables/useObjectEditor', async (original) => {
  const { useObjectEditor } = await original<typeof import('../composables/useObjectEditor')>()
  return {
    useObjectEditor: () => {
      const editor = useObjectEditor()
      state.editor ??= editor
      return editor
    },
  }
})
vi.mock('../modules/print/PrintButton.vue', () => ({ default: { render: () => null } }))
// The object page's action bar: effect 11 arrives as its "related" event.
vi.mock('../modules/catalog/ActionBar.vue', async () => {
  const { defineComponent } = await import('vue')
  return {
    default: defineComponent({
      props: { placements: { type: Array, default: () => [] } },
      emits: ['related'],
      setup(props, { emit }) {
        if (props.placements.includes('objbutton'))
          state.emitObject = (target: RelatedTarget) => emit('related', target)
        return () => null
      },
    }),
  }
})
vi.mock('../components/object/ObjectLogs.vue', () => ({ default: { render: () => null } }))
vi.mock('../components/object/ObjectForm.vue', () => ({ default: { render: () => null } }))
vi.mock('../components/object/ObjectChildTabs.vue', async () => {
  const { defineComponent } = await import('vue')
  return {
    default: defineComponent({
      setup(_, { expose }) {
        expose({
          hasDirty: () => false,
          hasListDirty: () => false,
          validateObjects: async () => true,
          saveObjects: async () => true,
        })
        return () => null
      },
    }),
  }
})
// The list: its toolbar action bar forwards effect 11 as the table's "related" event.
vi.mock('../components/list/DataTable.vue', async () => {
  const { defineComponent } = await import('vue')
  return {
    default: defineComponent({
      props: {
        table: { type: String, required: true },
        initialFilter: { type: Object, default: undefined },
      },
      emits: ['related'],
      setup(props, { emit, expose }) {
        state.tables.push({
          table: props.table,
          initialFilter: props.initialFilter as Record<string, string> | undefined,
        })
        if (!state.emitList) state.emitList = (target: RelatedTarget) => emit('related', target)
        expose({ reload: vi.fn(), hasDirty: () => false, rows: [], start: 0, total: 0 })
        return () => null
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
  fields: [],
  tabs: [],
}
let app: App, host: HTMLElement
const flush = async () => {
  for (let i = 0; i < 20; i++) await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 0))
  for (let i = 0; i < 10; i++) await nextTick()
}
function setup() {
  vi.mocked(dataApi).mockImplementation(async (path) =>
    structuredClone(path.startsWith('/meta/') ? model : { id: 1 }),
  )
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(DataPage, { table: 'master', label: '父表' }))
  const passthrough = defineComponent({
    setup(_, { slots }) {
      return () => h('div', [slots.title?.(), slots.default?.(), slots.footer?.()])
    },
  })
  for (const name of ['a-modal', 'a-tag', 'a-alert', 'a-button', 'a-spin'])
    app.component(name, passthrough)
  app.mount(host)
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  state.editor = undefined
  state.tables = []
  state.emitList = undefined
  state.emitObject = undefined
  vi.clearAllMocks()
})
it('opens a filtered related list from the list toolbar (list:)', async () => {
  setup()
  await flush()
  state.emitList!({ table: 'child', filter: { master_id: '1' } })
  await flush()
  expect(state.tables).toContainEqual({ table: 'child', initialFilter: { master_id: '1' } })
})
it('opens a new related record from the list toolbar (new:)', async () => {
  setup()
  await flush()
  state.emitList!({ table: 'child', id: 0, parent: { table: 'master', id: 1 } })
  await flush()
  expect(state.editor!.current.value).toMatchObject({ table: 'child', id: null })
  expect(vi.mocked(dataApi).mock.calls.some(([path]) => path === '/meta/child')).toBe(true)
})
it('opens a filtered related list from the object page actions (list:)', async () => {
  setup()
  await flush()
  await state.editor!.open('master', 1)
  await flush()
  state.emitObject!({ table: 'child', filter: { master_id: '1' } })
  await flush()
  expect(state.tables).toContainEqual({ table: 'child', initialFilter: { master_id: '1' } })
})
