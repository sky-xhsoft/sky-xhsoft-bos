import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import ListFooter from './ListFooter.vue'
import type { LegendGroup } from './optionStyles'

let app: App
let host: HTMLDivElement
const props = () => ({
  filterSummary: '无（全部记录）',
  legends: [] as LegendGroup[],
  editing: false,
  canEdit: true,
  start: 0,
  rowCount: 1,
  total: 1,
  size: 20,
})
async function mount(
  extra: Partial<ReturnType<typeof props>> & { compact?: boolean; tree?: boolean } = {},
) {
  const state = reactive({ ...props(), ...extra })
  const clear = vi.fn(),
    refresh = vi.fn(),
    toggle = vi.fn(),
    scroll = vi.fn(),
    size = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(
      ListFooter,
      {
        ...state,
        onClear: clear,
        onRefresh: refresh,
        onToggleEditing: toggle,
        onScroll: scroll,
        onSize: size,
      },
      { quick: () => h('button', '子表查找') },
    ),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return { state, clear, refresh, toggle, scroll, size }
}
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('无过滤为灰色全部记录，有过滤保留完整摘要和清除事件', async () => {
  const { state, clear } = await mount()
  const filter = host.querySelector('[data-testid="current-filter"]')!
  expect(filter.textContent).toBe('全部记录')
  expect(filter.querySelector('button')).toBeNull()
  state.filterSummary = '(名称 包含 联系人) 并且 (可用 = Y)'
  await nextTick()
  expect(filter.classList.contains('filter-active')).toBe(true)
  expect(filter.querySelector('.filter-summary')?.textContent).toBe(state.filterSummary)
  filter.querySelector('button')!.click()
  expect(clear).toHaveBeenCalledOnce()
})
it('显示字典分组图例，范围、刷新和编辑模式名称保持可访问', async () => {
  const { state, refresh, toggle } = await mount()
  expect(host.querySelector('.page-navigation')).toBeNull()
  expect(host.querySelector('.legend')).toBeNull()
  state.legends = [
    {
      key: 'status',
      label: '状态',
      items: [{ value: '3', label: '待审批', cssclass: 'warning', tone: 'warning' }],
    },
  ]
  await nextTick()
  expect(host.querySelector('.list-legend')?.textContent).toMatch(/图例.*状态：.*待审批/)
  expect(host.querySelector('.list-tone-warning .list-style-dot')).not.toBeNull()
  expect(host.querySelector('.yes-dot')).toBeNull()
  expect(host.querySelector('.edit-mode-toggle')?.getAttribute('title')).toBe(
    '阅读模式：点击「打开」查看对象 / 编辑模式：直接编辑，保存后生效',
  )
  host.querySelector<HTMLButtonElement>('[aria-label="刷新"]')!.click()
  host.querySelector<HTMLButtonElement>('[role="switch"][aria-label="编辑模式"]')!.click()
  expect(refresh).toHaveBeenCalledOnce()
  expect(toggle).toHaveBeenCalledOnce()
  state.canEdit = false
  await nextTick()
  expect(host.querySelector('[role="switch"]')).toBeNull()
})
it('compact 不再挂载子表查找，底部不含分页', async () => {
  await mount({ compact: true, rowCount: 0, total: 0 })
  expect(host.querySelector('.list-footer-compact')).not.toBeNull()
  expect(host.textContent).not.toContain('子表查找')
  expect(host.querySelector('[role="switch"]')).toBeNull()
  expect(host.querySelector('[data-testid="page-range"]')).toBeNull()
})
