import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ReferencePicker from './ReferencePicker.vue'
import { api, type Field } from '../../api'
vi.mock('../../api', () => ({ api: vi.fn() }))
let app: App
let host: HTMLElement
async function settle() {
  for (let i = 0; i < 12; i++) await nextTick()
}
async function mount(multiple = false, named = false, many = false) {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  vi.mocked(api).mockImplementation(async (path) =>
    path.startsWith('/meta/')
      ? {
          name: 'demo',
          label: '演示',
          ak: 'name',
          fields: Array.from({ length: many ? 10 : 1 }, (_, index) => ({
            key: index ? 'extra' + index : 'name',
            label: '名称' + index,
            type: 'string',
            original: 'NAME',
            mask: '111111',
          })),
          layouts: [
            {
              id: 1,
              selections: [{ key: 'name', d: '名称' }],
              conditions: Array.from({ length: many ? 10 : 1 }, (_, index) => ({
                key: index ? 'extra' + index : 'name',
              })),
            },
          ],
          default_layout: 1,
          mask: 'Q',
        }
      : named
        ? {
            rows: [
              { id: 1, name: '甲' },
              { id: 2, name: '乙' },
            ],
            total: 2,
          }
        : [
            { id: 1, label: '甲' },
            { id: 2, label: '乙' },
          ],
  )
  const state = reactive({
    visible: true,
    multiple,
    field: {
      key: 'ref',
      label: '引用',
      reference: 8,
      ...(named ? { reference_name: 'demo' } : {}),
    } as Field,
  })
  const confirm = vi.fn(),
    jump = vi.fn(),
    visible = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ReferencePicker, { ...state, onConfirm: confirm, onJump: jump, 'onUpdate:visible': visible }),
  ).use(Arco)
  app.mount(host)
  await settle()
  return { state, confirm, jump, visible }
}
afterEach(async () => {
  app?.unmount()
  host?.remove()
  await settle()
  vi.resetAllMocks()
  vi.unstubAllGlobals()
})
it('single double-click returns exactly once even if selection also fires', async () => {
  const { confirm, visible } = await mount()
  const row = document.querySelector<HTMLElement>('.arco-table-body .arco-table-tr')!
  row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
  row.click()
  await settle()
  expect(confirm).toHaveBeenCalledExactlyOnceWith(1)
  expect(visible).toHaveBeenCalledExactlyOnceWith(false)
})
it('multiple double-click navigates without confirming, and row selection can be inverted/removed', async () => {
  const { confirm, jump } = await mount(true, true)
  const row = document.querySelector<HTMLElement>('.arco-table-body .arco-table-tr')!
  row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
  await settle()
  expect(jump).toHaveBeenCalledExactlyOnceWith('demo', 1)
  expect(confirm).not.toHaveBeenCalled()
  row.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click()
  await settle()
  const invert = document.querySelector<HTMLButtonElement>('[aria-label="反转条件甲"]')!
  invert.click()
  await settle()
  expect(document.querySelector('.reference-summary')?.textContent).toContain('不包含(甲)')
  const remove = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === '移除全部',
  )!
  remove.click()
  await settle()
  expect(document.querySelector('.reference-selected-list')?.textContent).toBe('')
})
it('paging reuses the applied query instead of pending conditions', async () => {
  await mount(false, true)
  const input = document.querySelector<HTMLInputElement>('.reference-condition input')!
  input.value = '甲'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await settle()
  document
    .querySelector<HTMLFormElement>('.reference-conditions')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  input.value = '未应用'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await settle()
  const refresh = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === '刷新',
  )!
  refresh.click()
  await settle()
  const path = vi.mocked(api).mock.calls.at(-1)![0]
  expect(JSON.parse(new URL(path, 'http://local').searchParams.get('filter')!)).toEqual({
    name: { input: '甲' },
  })
})
it('ignores an old candidate response after the lookup is closed', async () => {
  const { state } = await mount()
  let resolve!: (value: unknown) => void
  vi.mocked(api).mockImplementationOnce(
    () =>
      new Promise((r) => {
        resolve = r
      }),
  )
  const refresh = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === '刷新',
  )!
  refresh.click()
  await settle()
  state.visible = false
  await settle()
  resolve([{ id: 9, label: '过期' }])
  await settle()
  state.visible = true
  await settle()
  expect(document.querySelector('.reference-picker')?.textContent).not.toContain('过期')
})

it('preserves manually expanded conditions across closing and reopening the same picker', async () => {
  const { state } = await mount(false, true, true)
  const more = () => document.querySelector<HTMLButtonElement>('.reference-search .query-more')!
  more().click()
  await settle()
  expect(more().textContent).toContain('收起')
  state.visible = false
  await settle()
  state.visible = true
  await settle()
  expect(more().textContent).toContain('收起')
})
