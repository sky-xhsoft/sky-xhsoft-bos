import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field, Model } from '../../api'
import FieldControl from './FieldControl.vue'
import { loadRichtextSanitizer, richtextSummary, richtextText } from './richtextDisplay'
import { validateObject } from '../object/validation'
const { loaded } = vi.hoisted(() => ({ loaded: vi.fn() }))
vi.mock('./RichtextEditor.vue', () => {
  loaded()
  return { __esModule: true, default: { template: '<div class="editor-loaded" />' } }
})
let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('sanitizes historical read-only HTML without loading the editor; loads edit branch on demand', async () => {
  const state = reactive({
    readonly: true,
    value:
      '<p>安全<strong>加粗</strong></p><img src="x" onerror="alert(1)"><script>alert(1)</script><iframe src="https://example.com"/>',
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: { key: 'rich', label: '富文本', type: 'text', display_type: 'richtext' } as Field,
      modelValue: state.value,
      readonly: state.readonly,
    }),
  ).use(ArcoVue)
  app.mount(host)
  await vi.waitFor(() =>
    expect(host.querySelector('.richtext-preview strong')?.textContent).toBe('加粗'),
  )
  expect(loaded).not.toHaveBeenCalled()
  expect(host.querySelector('script,iframe,[onerror],[src="x"]')).toBeNull()
  state.readonly = false
  await nextTick()
  await vi.waitFor(() => expect(host.querySelector('.editor-loaded')).not.toBeNull())
  expect(loaded).toHaveBeenCalledOnce()
})
it('limits HTML tags, attributes, CSS and URL schemes, including encoded attacks', async () => {
  const sanitize = await loadRichtextSanitizer()
  const id = 'a'.repeat(32)
  const clean = sanitize(
    `<h2>标题</h2><p style="color:red;text-align:center;position:fixed;background-image:url(javascript:x)"><u>下划线</u><s>删除</s></p><a href="mailto:a@b.com">邮件</a><img src="/api/files/${id}"><a href="/api/files/${id}">文件</a><img src="https://example.com/a.png">`,
  )
  expect(clean).toContain('<h2>标题</h2>')
  expect(clean).toContain('color: red')
  expect(clean).toContain('text-align: center')
  expect(clean).toContain('/api/files/' + id)
  for (const url of [
    'javascript:alert(1)',
    'data:text/html,x',
    '//evil.test/x',
    '/other',
    '/api/files/x',
    'mailto:a@b.com',
  ]) {
    const result = sanitize(`<p>x</p><img src="${url}" onerror="x">`)
    expect(result).not.toContain('src=')
    expect(result).not.toContain('onerror')
  }
  const bad = sanitize(
    '<script>bad</script><style>bad</style><iframe src="https://x">bad</iframe><p onclick="x" style="position:fixed;color:expression(x)">安全</p><a href="java&#x73;cript:x">链接</a>',
  )
  expect(bad).not.toMatch(/script|iframe|style=|onclick|javascript|expression/)
  expect(sanitize('<p><br></p>')).toBe('')
  expect(sanitize('<p>&nbsp; </p>')).toBe('')
})
it('validates length and required against sanitized HTML', async () => {
  await loadRichtextSanitizer()
  const model = {
    fields: [
      {
        key: 'v',
        label: '内容',
        type: 'text',
        display_type: 'richtext',
        max_length: 8,
        required: true,
        physical: true,
        modifiable: true,
        mask: '1111111111',
      },
    ],
  } as Model
  expect(
    validateObject(model, { v: '<p>中</p><script>' + 'x'.repeat(50) + '</script>' }, true),
  ).toEqual({})
  expect(validateObject(model, { v: '<p>中文</p>' }, true).v).toContain('超出最大长度')
  expect(validateObject(model, { v: '<p><br></p>' }, true).v).toContain('为必填项')
})
it('produces a pure text summary and complete text tooltip without live nodes', () => {
  const html = '<p>甲 &amp; 乙</p><script>bad()</script><p>' + '文'.repeat(120) + '</p>'
  expect(richtextText(html)).toBe('甲 & 乙 ' + '文'.repeat(120))
  expect([...richtextSummary(html)]).toHaveLength(101)
  expect(richtextSummary(html)).toMatch(/…$/)
})
