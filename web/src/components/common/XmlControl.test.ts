import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field } from '../../api'
import FieldControl from './FieldControl.vue'
import { xmlError, xmlText, highlightXML } from './xmlDisplay'
let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
async function mount(value: string, readonly = false) {
  const state = reactive({ value, readonly })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: {
        key: 'xml',
        label: 'XML内容',
        type: 'text',
        display_type: 'xml',
        display_rows: 5,
      } as Field,
      modelValue: state.value,
      readonly: state.readonly,
      'onUpdate:modelValue': (v: unknown) => {
        state.value = String(v)
      },
    }),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return state
}
it('validates XML documents, empty values, namespaces and error locations', () => {
  for (const value of [
    '',
    ' ',
    '<parsererror/>',
    '<r><![CDATA[<!DOCTYPE text>]]></r>',
    '<r/>',
    '<r xmlns:x="urn:x" x:a="1"><x:a/></r>',
    '<!--前言--><r><![CDATA[<>&]]></r>',
  ])
    expect(xmlError(value), value).toBe('')
  for (const value of [
    '<r>',
    '<r>\n<a></r>',
    '<a/><b/>',
    'text',
    '<r a="1" a="2"/>',
    '<!DOCTYPE r><r/>',
    '<x:r/>',
  ])
    expect(xmlError(value), value).toMatch(/不是有效的 XML：第\d+行第\d+列/)
})
it('formats two spaces without changing mixed content, CDATA, attributes or xml:space', () => {
  expect(xmlText('<r><a v="&quot;">甲</a><b/></r>')).toBe(
    '<r>\n  <a v="&quot;">甲</a>\n  <b/>\n</r>',
  )
  for (const value of [
    '<p>甲 <b>乙</b> 丙</p>',
    '<r><![CDATA[ <b> & ]]></r>',
    '<r xml:space="preserve"> <a/>  <b/> </r>',
  ])
    expect(xmlText(value)).toBe(value)
  expect(xmlText('<r>')).toBe('<r>')
  const value = '<?xml version="1.0"?><r><a/></r>'
  expect(xmlText(value)).toBe('<?xml version="1.0"?>\n<r>\n  <a/>\n</r>')
})
it('escapes all user text while coloring tag, attribute and value tokens', () => {
  const input = '<img src="x" onerror="alert(1)"/><r>&lt;script&gt;</r>'
  const el = document.createElement('pre')
  el.innerHTML = highlightXML(input)
  expect(el.textContent).toBe(input)
  expect(el.querySelector('img,script,r')).toBeNull()
  for (const cls of ['xml-tag', 'xml-attr', 'xml-value'])
    expect(el.querySelector('.' + cls)).not.toBeNull()
})
it('validates on blur and formats the editable textarea', async () => {
  const state = await mount('<r>')
  const input = host.querySelector('textarea')!
  expect(input.rows).toBe(5)
  expect(host.querySelector('[role="alert"]')).toBeNull()
  input.dispatchEvent(new Event('blur'))
  await nextTick()
  expect(host.querySelector('[role="alert"]')!.textContent).toMatch(/第\d+行第\d+列/)
  input.value = '<r><a/></r>'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  expect(host.querySelector('[role="alert"]')).toBeNull()
  host.querySelector('button')!.click()
  await nextTick()
  expect(state.value).toBe('<r>\n  <a/>\n</r>')
})
it('collapses after twelve lines and never creates user tags in read mode', async () => {
  const value = '<r>' + '<img src="x" onerror="alert(1)"/>'.repeat(15) + '</r>'
  const state = await mount(value, true)
  expect(host.querySelector('pre')!.textContent!.split('\n')).toHaveLength(12)
  expect(host.querySelector('pre img')).toBeNull()
  host.querySelector('button')!.click()
  await nextTick()
  expect(host.querySelector('pre')!.textContent).toBe(xmlText(value))
  state.value = '<r/>'
  await nextTick()
  expect(host.querySelector('button')).toBeNull()
})
