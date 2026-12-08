import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field, Model } from '../../api'
import ListToolbar from './ListToolbar.vue'
import ChildQuickSearch from './ChildQuickSearch.vue'

let app: App
let host: HTMLDivElement
async function mount(
  quick = false,
  extra: {
    compact?: boolean
    mask?: string
    canEdit?: boolean
    slots?: boolean
    dirtyCount?: number
  } = {},
) {
  const state = reactive({
    compact: extra.compact ?? false,
    model: extra.mask === undefined ? undefined : ({ mask: extra.mask } as Model),
    canEdit: extra.canEdit ?? false,
    dirtyCount: extra.dirtyCount ?? 0,
    saving: false,
    loading: false,
    fields: [{ key: 'name', label: '名称', uppercase: true } as Field],
  })
  const search = vi.fn(),
    quickSearch = vi.fn(),
    configure = vi.fn(),
    favorite = vi.fn()
  const events = {
    create: vi.fn(),
    save: vi.fn(),
    remove: vi.fn(),
    refresh: vi.fn(),
    cancel: vi.fn(),
    toggleEditing: vi.fn(),
  }
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(
      ListToolbar,
      {
        compact: state.compact,
        model: state.model,
        canEdit: state.canEdit,
        editing: true,
        dirtyCount: state.dirtyCount,
        saving: state.saving,
        onCreate: events.create,
        onSave: events.save,
        onRemove: events.remove,
        onRefresh: events.refresh,
        onCancel: events.cancel,
        onToggleEditing: events.toggleEditing,
        selectedCount: 1,
        total: 2,
        onSearch: search,
        onConfigure: configure,
        onFavorite: favorite,
      },
      {
        ...(quick
          ? {
              quick: () =>
                h(ChildQuickSearch, {
                  fields: state.fields,
                  loading: state.loading,
                  onSearch: quickSearch,
                }),
            }
          : {}),
        ...(extra.slots
          ? {
              actions: () => h('button', { class: 'list-action' }, '列表动作'),
              more: () => h('button', { class: 'more-action' }, '更多'),
              extension: () => h('div', { class: 'extension' }, '扩展'),
            }
          : {}),
      },
    ),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return { state, search, quickSearch, configure, favorite, events }
}
function buttons() {
  return [...host.querySelectorAll<HTMLButtonElement>('.toolbar-query-actions button')]
}
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('普通列表仍有查找、配置和收藏夹，保留原事件', async () => {
  const { search, configure, favorite } = await mount()
  expect(buttons().map((b) => b.textContent?.trim())).toEqual(['查找', '配置', '☆ 收藏夹'])
  for (const button of buttons()) button.click()
  expect(search).toHaveBeenCalledOnce()
  expect(configure).toHaveBeenCalledOnce()
  expect(favorite).toHaveBeenCalledOnce()
  expect(host.querySelector('.toolbar-with-quick-search')).toBeNull()
})
it('子表查询替换默认查找并紧邻配置，提交当前字段、转换大写，空值仍可提交', async () => {
  const { state, search, quickSearch } = await mount(true)
  const actions = host.querySelector('.toolbar-query-actions')!
  const form = actions.querySelector('form')!
  expect(actions.firstElementChild).toBe(form)
  expect(form.nextElementSibling?.textContent?.trim()).toBe('配置')
  expect(buttons().filter((b) => b.textContent?.trim() === '查找')).toHaveLength(1)
  expect(host.querySelector('.toolbar-with-quick-search')).not.toBeNull()
  const input = form.querySelector<HTMLInputElement>('input[aria-label="查找值"]')!
  input.value = 'contact'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  form.dispatchEvent(new Event('submit', { cancelable: true }))
  expect(quickSearch).toHaveBeenLastCalledWith('name', 'CONTACT')
  expect(search).not.toHaveBeenCalled()
  state.fields = [{ key: 'hours', label: '金额' } as Field]
  await nextTick()
  input.value = ''
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  form.dispatchEvent(new Event('submit', { cancelable: true }))
  expect(quickSearch).toHaveBeenLastCalledWith('hours', '')
  state.loading = true
  await nextTick()
  expect(form.querySelector('button')!.disabled).toBe(true)
  form.dispatchEvent(new Event('submit', { cancelable: true }))
  expect(quickSearch).toHaveBeenCalledTimes(2)
})

it('明细DOM先操作后查询，quick/actions/more/extension各归原插槽，操作及编辑事件保留', async () => {
  const { events } = await mount(true, {
    compact: true,
    mask: 'AMDQ',
    canEdit: true,
    slots: true,
    dirtyCount: 2,
  })
  const toolbar = host.querySelector('.toolbar-detail')!
  const record = toolbar.querySelector('.toolbar-record-actions')!
  const query = toolbar.querySelector('.toolbar-query-actions')!
  expect(toolbar.firstElementChild).toBe(record)
  expect(record.nextElementSibling).toBe(query)
  expect(query.nextElementSibling?.className).toBe('extension')
  expect(
    [...record.querySelectorAll('button:not([role="switch"])')].map((b) => b.textContent?.trim()),
  ).toEqual(['＋ 新增', '保存', '删除', '刷新', '更多', '列表动作', '取消修改'])
  expect(query.querySelector('.child-quick-search')).not.toBeNull()
  expect(query.querySelector('.list-action')).toBeNull()
  expect(query.querySelector('.more-action')).toBeNull()
  for (const button of record.querySelectorAll<HTMLButtonElement>('button')) button.click()
  for (const event of Object.values(events)) expect(event).toHaveBeenCalledOnce()
})
it.each(['Q', '', undefined])(
  '明细无quick或写权限（mask=%s）仍先刷新后默认查询，事件可用',
  async (mask) => {
    const { search, events } = await mount(false, { compact: true, mask })
    const toolbar = host.querySelector('.toolbar-detail')!
    expect(toolbar.firstElementChild?.className).toBe('toolbar-record-actions')
    expect(toolbar.firstElementChild?.textContent?.trim()).toBe('刷新')
    expect(buttons().map((b) => b.textContent?.trim())).toEqual(['查找', '配置', '☆ 收藏夹'])
    expect(host.querySelector('[role="switch"]')).toBeNull()
    host.querySelector<HTMLButtonElement>('.toolbar-record-actions button')!.click()
    buttons()[0]!.click()
    expect(events.refresh).toHaveBeenCalledOnce()
    expect(search).toHaveBeenCalledOnce()
  },
)
it('主列表插槽和取消修改仍在查询组，顺序不变且不新增编辑开关', async () => {
  await mount(false, { mask: 'AMDQ', canEdit: true, slots: true, dirtyCount: 1 })
  const toolbar = host.querySelector('.template-toolbar')!
  expect(toolbar.firstElementChild?.className).toBe('toolbar-query-actions')
  expect(buttons().map((b) => b.textContent?.trim())).toEqual([
    '查找',
    '配置',
    '☆ 收藏夹',
    '列表动作',
    '取消修改',
  ])
  expect(host.querySelector('.toolbar-record-actions .more-action')).not.toBeNull()
  expect(host.querySelector('.toolbar-detail')).toBeNull()
  expect(host.querySelector('[role="switch"]')).toBeNull()
})
