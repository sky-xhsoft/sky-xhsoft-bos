import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ReferenceSelectionSummary from './ReferenceSelectionSummary.vue'
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('renders explicit exclusions and server counts and delegates inversion/removal without mutating selection', async () => {
  const state = reactive({
    selected: { 1: { id: 1, label: '<甲>' } },
    excluded: { 1: true },
    rules: [{ filter: { name: '甲' }, label: '名称包含甲', count: 501, exclude: false }],
    removing: [] as number[],
    selectedCount: 1,
    preview: { included: 501, excluded: 1, ids: [], excluded_ids: [1] },
  })
  const invert = vi.fn(),
    removeAll = vi.fn(),
    removeSelected = vi.fn(),
    removing = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ReferenceSelectionSummary, {
      ...state,
      onInvert: invert,
      onRemoveAll: removeAll,
      onRemoveSelected: removeSelected,
      'onUpdate:removing': removing,
    }),
  ).use(Arco)
  app.mount(host)
  expect(host.querySelector('h3 small')?.textContent).toBe('502')
  expect(host.querySelector('.reference-condition-entry')?.textContent).toContain('501 项')
  expect(host.querySelector('甲')).toBeNull()
  const buttons = [...host.querySelectorAll<HTMLButtonElement>('button')]
  expect(buttons.find((b) => b.textContent?.trim() === '移除选中行')!.disabled).toBe(true)
  host.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click()
  expect(removing).toHaveBeenCalledWith([1])
  expect(state.removing).toEqual([])
  state.removing = [1]
  await nextTick()
  buttons.forEach((b) => b.click())
  expect(invert).toHaveBeenCalledWith(1)
  expect(removeAll).toHaveBeenCalledOnce()
  expect(removeSelected).toHaveBeenCalledOnce()
  expect(state.selected[1].label).toBe('<甲>')
})
