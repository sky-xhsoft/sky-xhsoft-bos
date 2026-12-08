import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import type { GridApi } from 'ag-grid-community'
import ListGrid from './ListGrid.vue'
const ag = vi.hoisted(() => ({
  emit: undefined as undefined | ((event: string, value: unknown) => void),
}))
vi.mock('ag-grid-vue3', () => ({
  AgGridVue: defineComponent({
    emits: [
      'grid-ready',
      'row-double-clicked',
      'selection-changed',
      'cell-value-changed',
      'sort-changed',
      'new-columns-loaded',
    ],
    setup(_, { emit }) {
      ag.emit = (event, value) => emit(event as 'grid-ready', value)
      return () => h('div', { class: 'ag-mock' })
    },
  }),
}))
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('keeps empty/loading/filter behavior and forwards AG events without changing their objects', async () => {
  const state = reactive({
    rows: [] as { id: number }[],
    columns: [],
    loading: false,
    editing: false,
    filtered: true,
    sortPriority: () => undefined,
  })
  const clear = vi.fn(),
    ready = vi.fn(),
    select = vi.fn(),
    open = vi.fn(),
    changed = vi.fn(),
    sort = vi.fn(),
    columns = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ListGrid, {
      ...state,
      onClear: clear,
      onReady: ready,
      onSelect: select,
      onOpen: open,
      onChanged: changed,
      onSort: sort,
      onColumnsReady: columns,
    }),
  ).use(Arco)
  app.mount(host)
  expect(host.querySelector('.grid-empty')?.textContent).toContain('暂无数据')
  host.querySelector<HTMLButtonElement>('.grid-empty button')!.click()
  expect(clear).toHaveBeenCalledOnce()
  state.loading = true
  await nextTick()
  expect(host.querySelector('.grid-empty')).toBeNull()
  state.loading = false
  state.filtered = false
  await nextTick()
  expect(host.querySelector('.grid-empty button')).toBeNull()
  const api = { isDestroyed: () => false, getSelectedRows: () => [{ id: 2 }] } as unknown as GridApi
  ag.emit!('grid-ready', { api })
  expect(ready).toHaveBeenCalledWith(api)
  ag.emit!('selection-changed', { api })
  expect(select).toHaveBeenCalledWith([{ id: 2 }])
  const event = { data: { id: 2 } }
  ag.emit!('cell-value-changed', event)
  ag.emit!('sort-changed', event)
  ag.emit!('new-columns-loaded', {})
  expect(changed.mock.calls[0]?.[0]).toBe(event)
  expect(sort.mock.calls[0]?.[0]).toBe(event)
  expect(columns).toHaveBeenCalledOnce()
  ag.emit!('row-double-clicked', event)
  expect(open).toHaveBeenCalledExactlyOnceWith(2)
  state.editing = true
  await nextTick()
  ag.emit!('row-double-clicked', event)
  expect(open).toHaveBeenCalledOnce()
})
