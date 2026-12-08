/* eslint-disable vue/one-component-per-file -- Focused child editing surface with list widgets stubbed. */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App, type Ref } from 'vue'
import DataTable from './DataTable.vue'
import type { Tab } from '../../api'
import { Modal } from '@arco-design/web-vue'
import { useCloseScope } from '../common/closeScope'
import { Message } from '../common/messages'
vi.mock('../common/messages', () => ({ Message: { warning: vi.fn() } }))
vi.mock('@arco-design/web-vue', async (original) => ({
  ...(await original<typeof import('@arco-design/web-vue')>()),
  Modal: { confirm: vi.fn() },
}))
const state = vi.hoisted(() => ({
  activate: vi.fn(),
  opened: vi.fn(),
  loading: undefined as Ref<boolean> | undefined,
  saving: undefined as Ref<boolean> | undefined,
  dirtyCount: undefined as Ref<number> | undefined,
}))
vi.mock('../../composables/useListTable', async () => {
  const { ref } = await import('vue')
  return {
    useListTable: () => ({
      model: ref({ name: 'child', mask: 'AMDQ', fields: [], layouts: [], tabs: [] }),
      selected: ref([]),
      rows: ref([]),
      quickFields: ref([]),
      dirtyCount: (state.dirtyCount = ref(0)),
      saving: (state.saving = ref(false)),
      loading: (state.loading = ref(false)),
      listMenu: ref([]),
      columns: ref([]),
      legends: ref([]),
      error: ref(''),
      load: vi.fn(),
    }),
  }
})
vi.mock('../object/NewRowForm.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      setup(_p, { expose }) {
        expose({
          activate: state.activate,
          hasDirty: () => false,
          isBusy: () => false,
          cancel: vi.fn(),
        })
        return () => h('div', { class: 'row-panel' })
      },
    }),
  }
})
vi.mock('./ListToolbar.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: { model: { type: Object, required: true }, compact: Boolean },
      emits: ['create'],
      setup(props, { emit }) {
        return () =>
          h(
            'div',
            { class: 'toolbar-stub', 'data-compact': props.compact },
            props.model?.mask.includes('A')
              ? [h('button', { class: 'create', onClick: () => emit('create') }, '新增')]
              : [],
          )
      },
    }),
  }
})
vi.mock('./ListGrid.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      emits: ['open'],
      setup(_p, { emit }) {
        return () => h('button', { class: 'row-open', onClick: () => emit('open', 12) }, '行操作')
      },
    }),
  }
})
vi.mock('./ListSubtotal.vue', () => ({ default: { render: () => null } }))
vi.mock('./ViewConfig.vue', () => ({ default: { render: () => null } }))
vi.mock('../../views/extensions', () => ({ resolveExtension: () => undefined }))
let app: App, host: HTMLElement
let closeScope: ReturnType<typeof useCloseScope>
async function setup(inline: string, menu: boolean, readonly = false) {
  host = document.createElement('div')
  document.body.append(host)
  const relation: Tab = {
    table: 'child',
    label: '子表',
    foreign_key: 'parent_id',
    inline,
    is_menu_object: menu,
    display_mode: 'I',
  }
  app = createApp({
    setup() {
      closeScope = useCloseScope(
        () => false,
        () => false,
      )
      return () =>
        h(DataTable, {
          table: 'child',
          parent: { table: 'master', id: 1 },
          compact: true,
          relation,
          readonly,
          onOpen: state.opened,
        })
    },
  })
  app.component(
    'AAlert',
    defineComponent({
      setup(_props, { slots }) {
        return () => h('div', slots.default?.())
      },
    }),
  )
  app.mount(host)
  await nextTick()
  expect(host.querySelector('.toolbar-stub')?.getAttribute('data-compact')).toBe('true')
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.clearAllMocks()
})
it.each([
  ['Y', true, true, false],
  ['Y', false, true, false],
  ['B', true, true, false],
  ['N', true, false, true],
  ['N', false, false, false],
  ['NP', false, false, true],
  ['NS', true, false, false],
  ['', false, false, false],
] as const)('%s menu=%s: correct panel/new/open behavior', async (mode, menu, panel, popup) => {
  await setup(mode, menu)
  expect(!!host.querySelector('.row-panel')).toBe(panel)
  expect(!!host.querySelector('.create')).toBe(panel || popup)
  host.querySelector<HTMLButtonElement>('.row-open')!.click()
  await nextTick()
  if (panel) expect(state.activate).toHaveBeenCalledWith(12)
  else if (popup) expect(state.opened).toHaveBeenCalledWith(12)
  else {
    expect(state.activate).not.toHaveBeenCalled()
    expect(state.opened).not.toHaveBeenCalled()
  }
  host.querySelector<HTMLButtonElement>('.create')?.click()
  if (panel) expect(state.activate).toHaveBeenLastCalledWith(null)
  else if (popup) expect(state.opened).toHaveBeenLastCalledWith(null)
  expect(host.textContent?.includes('商品/数量编辑尚未支持')).toBe(mode === 'B')
})
it('readonly parent hides creation without removing the row view', async () => {
  await setup('Y', true, true)
  expect(host.querySelector('.create')).toBeNull()
  expect(host.querySelector('.row-panel')?.getAttribute('readonly')).not.toBeNull()
  host.querySelector<HTMLButtonElement>('.row-open')!.click()
  expect(state.activate).toHaveBeenCalledWith(12)
})

it('allows a parent close while an unchanged child list reloads, protects real writes and drafts', async () => {
  await setup('Y', true)
  state.loading!.value = true
  const close = vi.fn()
  closeScope.requestClose(close)
  expect(close).toHaveBeenCalledOnce()
  expect(Modal.confirm).not.toHaveBeenCalled()
  state.saving!.value = true
  closeScope.requestClose(close)
  expect(close).toHaveBeenCalledOnce()
  expect(Message.warning).toHaveBeenCalledWith('正在处理操作，请稍后再关闭')
  state.saving!.value = false
  state.dirtyCount!.value = 1
  closeScope.requestClose(close)
  expect(close).toHaveBeenCalledOnce()
  expect(Modal.confirm).toHaveBeenCalledOnce()
})
