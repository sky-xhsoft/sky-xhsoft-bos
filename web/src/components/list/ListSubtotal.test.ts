import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field, Row } from '../../api'
import ListSubtotal from './ListSubtotal.vue'
let app: App
let host: HTMLDivElement
const field = (key: string, label: string, coltype?: string) =>
  ({
    key,
    label,
    coltype,
    summethod: 'sum',
    type: 'number',
  }) as Field
async function mount(fields: Field[], rows: Row[]) {
  const state = reactive({
    fields,
    rows,
    loading: false,
    subtotal: undefined as Record<string, unknown> | undefined,
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(ListSubtotal, { ...state })).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return { state }
}
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('页合计和总合计按 NUMBER(p,s) 固定小数、整数及千分位格式化', async () => {
  const { state } = await mount(
    [
      field('qty', '数量', 'NUMBER(10)'),
      field('amount', '金额', 'NUMBER(12,2)'),
      field('score', '评分', 'number(10, 0)'),
      field('weight', '重量', ' NUMBER(12,3) '),
    ],
    [
      { id: 1, qty: 1000, amount: '1280.50', score: 80, weight: '0.123' },
      { id: 2, qty: 3, amount: 0, weight: 0.2 },
    ],
  )
  const items = () =>
    [...host.querySelectorAll('.subtotal-item')].map((el) =>
      el.textContent?.replace(/\s+/g, ' ').trim(),
    )
  expect(items()).toEqual(['数量 1,003', '金额 1,280.50', '评分 80', '重量 0.323'])
  expect(host.querySelector('[data-testid="full-subtotal"]')).toBeNull()
  state.subtotal = { qty: 2000, amount: '2500.5', score: 160, weight: 1 }
  await nextTick()
  expect(items().slice(4)).toEqual(['数量 2,000', '金额 2,500.50', '评分 160', '重量 1.000'])
})
it('忽略草稿，空值为零；无精度声明保留小数，不显示非 sum 字段', async () => {
  await mount(
    [
      field('amount', '金额', 'NUMBER(12,2)'),
      field('other', '其他'),
      { ...field('hidden', '不合计'), summethod: 'avg' },
    ],
    [
      { id: -1, amount: 999, other: 999 },
      { id: 1, amount: null, other: 1.234567 },
      { id: 2, amount: '', other: 0 },
    ],
  )
  expect(host.textContent).toContain('金额 0.00')
  expect(host.textContent).toContain('其他 1.234567')
  expect(host.textContent).not.toContain('不合计')
})
it('没有 sum 字段时不渲染；自动加载显示状态且始终没有计算按钮', async () => {
  const { state } = await mount([], [])
  expect(host.querySelector('[data-testid="list-subtotal"]')).toBeNull()
  state.fields = [field('amount', '金额', 'NUMBER(12,2)')]
  state.loading = true
  await nextTick()
  expect(host.querySelector('[role="status"]')?.textContent).toBe('总合计加载中…')
  expect(host.querySelector('button')).toBeNull()
  state.loading = false
  await nextTick()
  expect(host.querySelector('[role="status"]')).toBeNull()
  expect(host.textContent).toContain('页合计')
  expect(host.querySelector('[data-testid="full-subtotal"]')).toBeNull()
})
