import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import OptionControl from './OptionControl.vue'
import type { Field } from '../../api'
import type { Choice } from './selectionControl'

let app: App
let host: HTMLDivElement
vi.stubGlobal(
  'ResizeObserver',
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
)
afterEach(() => {
  app?.unmount()
  host?.remove()
  document.body.innerHTML = ''
})
async function mount(kind: string, value: unknown = null, choices?: Choice[]) {
  const model = ref(value)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(OptionControl, {
      field: { label: '选项', option_group: 1, display_type: kind } as Field,
      modelValue: model.value,
      choices: choices ?? [
        { value: 'A', label: '新增' },
        { value: 'M', label: '修改' },
        { value: 'D', label: '删除', disabled: true },
      ],
      'onUpdate:modelValue': (value) => {
        model.value = value
      },
    }),
  )
  app.use(Arco)
  app.mount(host)
  await nextTick()
  return model
}
async function click(selector: string) {
  const element = document.querySelector<HTMLElement>(selector)
  expect(element).toBeTruthy()
  element!.click()
  await nextTick()
}
it('radio and yes/no checkbox persist option values and N when unchecked', async () => {
  const model = await mount('radio')
  await click('.arco-radio input')
  expect(model.value).toBe('A')
  host
    .querySelector('input')!
    .dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
  await nextTick()
  expect(model.value).toBe('M')
  expect(host.querySelectorAll('input[tabindex="0"]')).toHaveLength(1)
  app.unmount()
  host.remove()
  const check = await mount('check', 'Y')
  await click('.arco-checkbox input')
  expect(check.value).toBe('N')
})
it('checkbox group stores group order and displays partial selection above eight options', async () => {
  const choices = Array.from({ length: 9 }, (_, i) => ({ value: String(i), label: '选项' + i }))
  const model = await mount('checkbox-group', '3', choices)
  expect(host.querySelector('.arco-checkbox-indeterminate')).toBeTruthy()
  await click('.arco-checkbox input')
  expect(model.value).toBe('0,1,2,3,4,5,6,7,8')
  await click('.arco-checkbox input')
  expect(model.value).toBe('')
})
it('multi select keeps ordered tags, Backspace removes the last tag, clear removes all', async () => {
  const model = await mount('multiselect', 'A,M')
  const input = host.querySelector('input')!
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true }))
  await nextTick()
  expect(model.value).toBe('A')
  await click('.arco-select-view-clear-btn')
  expect(model.value).toBe('')
})
it('single select can clear a required value without choosing an inactive option', async () => {
  const model = await mount('select', 'A')
  await click('.arco-select-view-clear-btn')
  expect(model.value).toBeNull()
})

it('single select handles Enter, arrows and Escape without committing a cancelled choice', async () => {
  const model = await mount('select', 'A')
  const input = host.querySelector('input')!
  async function key(key: string) {
    input.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
    await nextTick()
  }
  await key('Enter')
  await key('ArrowDown')
  await key('Escape')
  expect(model.value).toBe('A')
  await key('Enter')
  await key('ArrowDown')
  await key('Enter')
  expect(model.value).toBe('M')
})

it('shows a saved inactive label while hiding that choice from the dropdown', async () => {
  await mount('select', 'D')
  expect(host.textContent).toContain('删除')
  await click('.arco-select-view')
  expect([...document.querySelectorAll('.arco-select-option')].map((el) => el.textContent)).toEqual(
    ['新增', '修改'],
  )
})

it('select-all only adds the popup search results and preserves other selections', async () => {
  const model = await mount('multiselect', 'A')
  await click('.arco-select-view')
  const input = document.querySelector<HTMLInputElement>('.option-select-search input')!
  input.value = 'm'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect([...document.querySelectorAll('.arco-select-option')].map((el) => el.textContent)).toEqual(
    ['修改'],
  )
  await click('.option-select-footer .arco-checkbox input')
  expect(model.value).toBe('A,M')
  expect(document.querySelector('.option-select-footer')).toBeTruthy()
})
