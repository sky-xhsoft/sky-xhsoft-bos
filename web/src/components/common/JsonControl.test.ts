import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field } from '../../api'
import FieldControl from './FieldControl.vue'
import { jsonError, jsonInputField, jsonText } from './jsonDisplay'

let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
async function mount(value: unknown, readonly = false, extra: Partial<Field> = {}) {
  const state = reactive({ value, readonly })
  const field = {
    key: 'payload',
    label: 'JSON内容',
    type: 'text',
    display_type: 'json',
    display_rows: 5,
    ...extra,
  } as Field
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field,
      modelValue: state.value,
      readonly: state.readonly,
      'onUpdate:modelValue': (v: unknown) => {
        state.value = v
      },
    }),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return state
}

it('validates complete JSON, permits empty values, and preserves invalid historical content', () => {
  for (const value of [undefined, null, '', '{}', '[1,true,null,"中"]', 'false', '0', '"文本"'])
    expect(jsonError(value)).toBe('')
  for (const value of [' ', '{', '{"a":1,}', '{}{}', '<script>'])
    expect(jsonError(value)).toMatch(/^不是有效的 JSON：.+/)
  expect(jsonText('{"a": [1, 2]}', false)).toBe('{"a":[1,2]}')
  expect(jsonText('{"a":1}')).toBe('{\n  "a": 1\n}')
  expect(jsonText('{bad')).toBe('{bad')
})

it('recognizes JSON-backed text without treating ordinary text areas as JSON', () => {
  const text = { display_type: 'textarea', coltype: 'VARCHAR2(4000)' } as Field
  expect(jsonInputField(text, 'ordinary text')).toBe(false)
  expect(jsonInputField(text, { a: 1 })).toBe(true)
  expect(jsonInputField(text, [1, 2])).toBe(true)
  expect(jsonInputField({ ...text, coltype: 'JSONB' }, '{bad')).toBe(true)
  expect(jsonInputField({ ...text, display_type: 'text' }, '{bad')).toBe(false)
  expect(jsonInputField({ ...text, display_type: 'json-form' }, '')).toBe(true)
  expect(jsonInputField({ ...text, display_type: 'scope-condition' }, '')).toBe(true)
})

it('shows errors on blur, clears them after correction and formats with two spaces', async () => {
  const state = await mount('{bad')
  const textarea = host.querySelector('textarea')!
  expect(textarea.rows).toBe(5)
  expect(host.querySelector('[role="alert"]')).toBeNull()
  textarea.dispatchEvent(new Event('blur'))
  await nextTick()
  expect(host.querySelector('[role="alert"]')!.textContent).toContain('不是有效的 JSON：')
  expect(textarea.getAttribute('aria-invalid')).toBe('true')
  host.querySelector('button')!.click()
  await nextTick()
  expect(state.value).toBe('{bad')
  textarea.value = '{"name":"甲","items":[1,2]}'
  textarea.dispatchEvent(new Event('input'))
  await nextTick()
  expect(host.querySelector('[role="alert"]')).toBeNull()
  host.querySelector('button')!.click()
  await nextTick()
  expect(state.value).toBe(JSON.stringify({ name: '甲', items: [1, 2] }, null, 2))
})

it('collapses only values longer than twelve lines and displays JSON as plain text', async () => {
  const value = JSON.stringify({
    items: Array.from({ length: 15 }, (_, i) => i),
    html: '<b>文本</b>',
  })
  const state = await mount(value, true)
  expect(host.querySelector('pre')!.textContent!.split('\n')).toHaveLength(12)
  expect(host.querySelector('button')!.textContent).toContain('展开')
  expect(host.querySelector('button')!.getAttribute('aria-label')).toBe('展开')
  host.querySelector('button')!.click()
  await nextTick()
  expect(host.querySelector('pre')!.textContent).toBe(jsonText(value))
  expect(host.querySelector('pre b')).toBeNull()
  expect(host.querySelector('button')!.getAttribute('aria-expanded')).toBe('true')
  expect(host.querySelector('button')!.getAttribute('aria-label')).toBe('收起')
  state.value = '{"short":true}'
  await nextTick()
  expect(host.querySelector('button')).toBeNull()
  expect(host.querySelector('pre')!.textContent).toBe('{\n  "short": true\n}')
})

it('formats object and array values in ordinary text areas without table-specific rules', async () => {
  const value = { parameters: [{ key: 'target' }], events: ['submit'] }
  const state = await mount(value, true, { display_type: 'textarea', coltype: 'JSONB' })
  expect(host.querySelector('.field-readonly')!.textContent).toBe(JSON.stringify(value, null, 2))
  state.readonly = false
  await nextTick()
  const textarea = host.querySelector('textarea')!
  expect(textarea.value).toBe(JSON.stringify(value, null, 2))
  textarea.value = '{bad'
  textarea.dispatchEvent(new Event('input'))
  await nextTick()
  expect(state.value).toBe('{bad')
})

it('keeps password fields masked when JSON is configured', async () => {
  await mount('{"secret":1}', true, { password: true })
  expect(host.querySelector('pre')).toBeNull()
  expect(host.querySelector('.field-readonly')!.textContent).toContain('******')
})
