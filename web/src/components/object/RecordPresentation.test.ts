import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App, type Component, type Slots } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import RecordDialogTitle from './RecordDialogTitle.vue'
import RecordNavigation from './RecordNavigation.vue'
import RecordSectionTabs from './RecordSectionTabs.vue'
let app: App, host: HTMLElement
async function mount(component: Component, props: object, slots?: Partial<Slots>) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(component, props, slots)).use(ArcoVue)
  app.mount(host)
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it.each([
  [null, false, '新增'],
  [4, false, '编辑'],
  [4, true, '查看'],
] as const)('renders the original title for id=%s viewOnly=%s', async (id, viewOnly, action) => {
  await mount(
    RecordDialogTitle,
    { path: '<目录>', label: '联系人', id, viewOnly },
    {
      maximize: () => [h('button', { class: 'maximize' }, '最大化')],
    },
  )
  expect(host.querySelector('.object-title > .object-path')?.textContent).toBe('<目录> / 联系人')
  expect(host.querySelector('h1')?.textContent).toBe(action + '联系人')
  expect(host.querySelector('.arco-tag')?.textContent ?? '').toBe(id ? '# 4' : '')
  expect(host.querySelector('.object-title > .maximize')).not.toBeNull()
})
it('keeps navigation controlled and gates each direction with the original busy/availability rules', async () => {
  const move = vi.fn()
  const props = reactive({
    dirty: true,
    loading: false,
    saving: false,
    canPrevious: false,
    canNext: true,
    onMove: move,
  })
  await mount(RecordNavigation, props)
  const [previous, next] = [...host.querySelectorAll('button')]
  expect(host.querySelector('.dirty-state')?.textContent).toBe('有未保存的修改')
  previous!.click()
  next!.click()
  expect(move.mock.calls).toEqual([[1]])
  props.canPrevious = true
  props.dirty = false
  await nextTick()
  previous!.click()
  expect(move.mock.calls).toEqual([[1], [-1]])
  expect(host.querySelector('.dirty-state')).toBeNull()
  props.loading = true
  await nextTick()
  expect(previous!.disabled).toBe(true)
  expect(next!.disabled).toBe(true)
  props.loading = false
  props.saving = true
  await nextTick()
  expect(previous!.disabled).toBe(true)
  expect(next!.disabled).toBe(true)
})
it('keeps section selection controlled, preserves counts/aria and skips unsaved child tabs with the keyboard', async () => {
  const select = vi.fn()
  const props = reactive({
    active: 'fields',
    persisted: false,
    disabled: false,
    tabs: ['first', 'second'].map((table) => ({ table, label: table, foreign_key: 'master_id' })),
    counts: { first: 0 },
    onSelect: select,
  })
  await mount(RecordSectionTabs, props)
  const [fields, first, second, logs] = [...host.querySelectorAll<HTMLButtonElement>('[role=tab]')]
  expect(first!.textContent?.trim()).toBe('first (0)')
  expect(second!.textContent?.trim()).toBe('second (—)')
  expect(first!.disabled).toBe(true)
  logs!.click()
  await nextTick()
  expect(select).toHaveBeenLastCalledWith('logs')
  expect(fields!.getAttribute('aria-selected')).toBe('true')
  fields!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
  expect(select).toHaveBeenLastCalledWith('logs')
  expect(document.activeElement).toBe(logs)
  props.persisted = true
  props.active = 'first'
  await nextTick()
  expect(first!.tabIndex).toBe(0)
  expect(fields!.tabIndex).toBe(-1)
  first!.dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }))
  expect(select).toHaveBeenLastCalledWith('logs')
  props.disabled = true
  await nextTick()
  expect([...host.querySelectorAll('button')].every((button) => button.disabled)).toBe(true)
})
