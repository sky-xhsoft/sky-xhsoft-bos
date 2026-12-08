import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App, type Component } from 'vue'
import Arco from '@arco-design/web-vue'
import ViewColumnEditDialog from './ViewColumnEditDialog.vue'
import ViewSaveDialog from './ViewSaveDialog.vue'
let app: App
let host: HTMLElement
async function settle() {
  for (let i = 0; i < 5; i++) await nextTick()
}
async function mount(component: Component, props: () => Record<string, unknown>) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(component, props())).use(Arco)
  app.mount(host)
  await settle()
}
function input(label: string, value: string) {
  const el = document.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)!
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  return el
}
function button(text: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === text,
  )!
}
afterEach(async () => {
  app?.unmount()
  host?.remove()
  await settle()
})
it('edits a local column draft, resets on the next column and delegates confirm/cancel', async () => {
  const state = reactive({ visible: true, column: { c: 'T.A', d: '甲' } }),
    confirm = vi.fn(),
    cancel = vi.fn()
  await mount(ViewColumnEditDialog, () => ({ ...state, onConfirm: confirm, onCancel: cancel }))
  input('字段引用', ' T.B ')
  input('描述', '乙')
  await settle()
  expect(state.column).toEqual({ c: 'T.A', d: '甲' })
  button('确定').click()
  await settle()
  expect(confirm).toHaveBeenCalledWith({ c: ' T.B ', d: '乙' })
  expect(state.visible).toBe(true)
  state.column = { c: 'T.C', d: '丙' }
  await settle()
  expect(document.querySelector<HTMLInputElement>('input[aria-label="描述"]')!.value).toBe('丙')
  button('取消').click()
  expect(cancel).toHaveBeenCalledOnce()
})
it('forwards save-name, sharing and keyboard intents without hiding itself', async () => {
  const name = vi.fn(),
    shared = vi.fn(),
    confirm = vi.fn(),
    cancel = vi.fn()
  await mount(ViewSaveDialog, () => ({
    visible: true,
    name: '模板#2',
    shared: false,
    'onUpdate:name': name,
    'onUpdate:shared': shared,
    onConfirm: confirm,
    onCancel: cancel,
  }))
  const el = input('新的模板名称', '新名称')
  expect(name).toHaveBeenCalledWith('新名称')
  document.querySelector<HTMLInputElement>('.querydef-shared input')!.click()
  expect(shared).toHaveBeenCalledWith(true)
  el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
  el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
  expect(confirm).toHaveBeenCalledOnce()
  // Native Escape also bubbles to the existing Arco modal handler.
  expect(cancel).toHaveBeenCalledTimes(2)
  expect(el.isConnected).toBe(true)
})
