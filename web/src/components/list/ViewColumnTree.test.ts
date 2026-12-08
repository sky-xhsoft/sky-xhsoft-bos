import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ViewColumnTree from './ViewColumnTree.vue'
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('preserves depth, lazy expansion intent, original node identity and independent root/error states', async () => {
  const node = { c: 'T.R', d: '<关联>', ref: true, loading: true },
    child = { c: 'T.R.N', d: '姓名' }
  const state = reactive({
    rows: [
      { node, depth: 0 },
      { node: child, depth: 1 },
    ],
    expanded: true,
    error: '',
    tableLabel: '演示',
  })
  const toggle = vi.fn(),
    select = vi.fn(),
    expanded = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ViewColumnTree, {
      ...state,
      onToggle: toggle,
      onSelect: select,
      'onUpdate:expanded': expanded,
    }),
  ).use(Arco)
  app.mount(host)
  expect([...host.querySelectorAll('.tree-row')].map((n) => n.getAttribute('aria-level'))).toEqual([
    '2',
    '3',
  ])
  expect(host.querySelector('.tree-row')?.textContent).toContain('加载中...')
  host.querySelector<HTMLButtonElement>('[aria-label="展开 <关联>"]')!.click()
  host.querySelector<HTMLAnchorElement>('a')!.click()
  expect(toggle.mock.calls[0]?.[0]).toBe(state.rows[0]!.node)
  expect(select.mock.calls[0]?.[0]).toBe(state.rows[0]!.node)
  host.querySelector<HTMLButtonElement>('.tree-node button')!.click()
  expect(expanded).toHaveBeenCalledWith(false)
  state.expanded = false
  state.error = '请求失败'
  await nextTick()
  expect(host.querySelectorAll('.tree-row')).toHaveLength(0)
  expect(host.textContent).toContain('请求失败')
})
