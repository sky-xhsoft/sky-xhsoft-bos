import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import ListPager from './ListPager.vue'

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
})
async function mount(extra: { rowCount?: number; total?: number; tree?: boolean } = {}) {
  const state = reactive({ start: 0, rowCount: 1, total: 1, size: 20, ...extra })
  const scroll = vi.fn()
  const size = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(ListPager, { ...state, onScroll: scroll, onSize: size })).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return { state, scroll, size }
}

it('页码范围和翻页按钮位于分页行：首页、上页、下页、末页与每页条数', async () => {
  const { state, scroll, size } = await mount({ rowCount: 0, total: 0 })
  expect(
    host!.querySelector('.list-pager .page-navigation [data-testid="page-range"]')?.textContent,
  ).toContain('第 0–0 条，共 0 条')
  expect(host!.querySelector<HTMLButtonElement>('[aria-label="下页"]')!.disabled).toBe(true)
  state.total = 35
  state.rowCount = 20
  await nextTick()
  host!.querySelector<HTMLButtonElement>('[aria-label="下页"]')!.click()
  expect(scroll).toHaveBeenCalledWith('next')
  host!.querySelector<HTMLButtonElement>('[aria-label="末页"]')!.click()
  expect(scroll).toHaveBeenCalledWith('end')
  const select = host!.querySelector('select')!
  select.value = '10'
  select.dispatchEvent(new Event('change'))
  expect(size).toHaveBeenCalledWith(10)
})

it('树形列表没有翻页按钮，只显示范围', async () => {
  await mount({ tree: true, total: 3, rowCount: 3 })
  expect(host!.querySelector('.page-navigation')).toBeNull()
  expect(host!.querySelector('.tree-range [data-testid="page-range"]')).not.toBeNull()
  expect(host!.querySelector('[aria-label="下页"]')).toBeNull()
})
