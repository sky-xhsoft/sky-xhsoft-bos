import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import { api, type Field, type Model } from '../../api'
import FieldControl from './FieldControl.vue'
import {
  attachmentError,
  fileName,
  maxAttachmentBytes,
  renderFileLink,
  safeFileURL,
  uploadAttachment,
} from './fileUpload'
import { validateObject } from '../object/validation'
vi.mock('../../api', async (original) => ({
  ...(await original<object>()),
  api: vi.fn(),
  csrfToken: () => 'csrf-file',
}))
let app: App
let host: HTMLDivElement
const field = {
  id: 181125,
  key: 'attachment',
  label: '附件链接',
  display_type: 'file',
  type: 'text',
  mask: '1111111111',
  modifiable: true,
  physical: true,
  max_length: 255,
} as Field
const url = '/api/files/abcdef0123456789abcdef0123456789'
const info = {
  url,
  filename: '操作手册.pdf',
  size: 2048,
  content_type: 'application/pdf',
  kind: 'attachment',
}
class XHR {
  static last: XHR
  upload: { onprogress?: (event: object) => void } = {}
  onload?: () => void
  onerror?: () => void
  status = 200
  responseText = JSON.stringify(info)
  headers: Record<string, string> = {}
  withCredentials = false
  method = ''
  url = ''
  body?: FormData
  open(method: string, path: string) {
    this.method = method
    this.url = path
  }
  setRequestHeader(key: string, value: string) {
    this.headers[key] = value
  }
  send(body: FormData) {
    this.body = body
    XHR.last = this
  }
  finish(status = 200, body = JSON.stringify(info)) {
    this.status = status
    this.responseText = body
    this.onload?.()
  }
}
const flush = async () => {
  await new Promise((r) => setTimeout(r, 0))
  await nextTick()
}
beforeEach(() => {
  vi.stubGlobal('XMLHttpRequest', XHR)
  vi.mocked(api).mockResolvedValue(info)
  host = document.createElement('div')
  document.body.append(host)
})
afterEach(() => {
  app?.unmount()
  host.remove()
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})
async function mount(value: unknown = '', readonly = false, disabled = false) {
  const model = ref(value)
  app = createApp(() =>
    h(FieldControl, {
      field,
      modelValue: model.value,
      readonly,
      disabled,
      'onUpdate:modelValue': (v) => {
        model.value = v
      },
    }),
  ).use(ArcoVue)
  app.mount(host)
  await flush()
  return model
}
function button(label: string) {
  return Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === label,
  )!
}
function pick(file = new File(['%PDF-1.4\n%%EOF'], '操作手册.pdf', { type: 'application/pdf' })) {
  const input = host.querySelector<HTMLInputElement>('input[type=file]')!
  Object.defineProperty(input, 'files', { value: [file], configurable: true })
  input.dispatchEvent(new Event('change'))
}
it('空态切换外链，名称取URL末段，清除和只读安全链接', async () => {
  const value = await mount()
  expect(host.textContent).toContain('最大 20MB')
  expect(host.querySelector('input[type=text]')).toBeNull()
  button('填写外部链接').click()
  await nextTick()
  const input = host.querySelector<HTMLInputElement>('input[type=text]')!
  input.value = 'https://example.com/%E6%89%8B%E5%86%8C.pdf?token=1'
  input.dispatchEvent(new Event('input'))
  await flush()
  expect(value.value).toContain('https://')
  expect(host.querySelector('.file-name')?.textContent).toBe('手册.pdf')
  expect(host.textContent).toContain('外部链接')
  expect(host.querySelector('a')?.textContent).toBe('打开')
  button('清除').click()
  await flush()
  expect(value.value).toBe('')
})
it('上传显示进度并禁用全部操作，成功显示名称大小并可替换清除', async () => {
  const value = await mount()
  pick()
  await nextTick()
  const xhr = XHR.last
  expect(xhr.url).toBe('/api/files?kind=attachment')
  expect(xhr.headers['X-XHSKY-CSRF']).toBe('csrf-file')
  expect(xhr.withCredentials).toBe(true)
  expect((xhr.body?.get('file') as File).name).toBe('操作手册.pdf')
  xhr.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 2 })
  await nextTick()
  expect(host.textContent).toContain('上传中 50%')
  expect(Array.from(host.querySelectorAll('button')).every((b) => b.disabled)).toBe(true)
  xhr.finish()
  await flush()
  expect(value.value).toBe(url)
  expect(host.textContent).toContain('操作手册.pdf')
  expect(host.textContent).toContain('2.0 KB')
  expect(host.querySelector('a')?.getAttribute('download')).toBe('')
  const input = host.querySelector<HTMLInputElement>('input[type=file]')!
  const click = vi.spyOn(input, 'click')
  button('替换').click()
  expect(click).toHaveBeenCalled()
  button('清除').click()
  await nextTick()
  expect(value.value).toBe('')
})
it('拖放上传，服务端错误不丢原值，禁用态忽略拖放', async () => {
  const value = await mount('https://example.com/old.pdf')
  const event = new Event('drop', { cancelable: true })
  Object.defineProperty(event, 'dataTransfer', { value: { files: [new File(['pdf'], 'new.pdf')] } })
  host.querySelector('.file-field')!.dispatchEvent(event)
  await nextTick()
  XHR.last.finish(415, JSON.stringify({ error: '文件类型不支持' }))
  await flush()
  expect(host.querySelector('[role=alert]')?.textContent).toBe('文件类型不支持')
  expect(value.value).toBe('https://example.com/old.pdf')
})
it('只读上传附件显示原名链接；禁用编辑不能上传或清除', async () => {
  await mount(url, true)
  expect(host.querySelector('a')?.textContent).toContain('操作手册.pdf')
  expect(host.querySelector('a')?.getAttribute('href')).toBe(url)
  expect(host.querySelector('input')).toBeNull()
  app.unmount()
  await mount(url, false, true)
  expect(host.querySelector('input[type=file]')).toBeNull()
  expect(button('清除')).toBeUndefined()
})
it('类型、大小和非JSON服务器错误均为中文', async () => {
  expect(attachmentError({ type: 'text/html', size: 10 })).toContain('类型不支持')
  expect(attachmentError({ type: 'image/svg+xml', size: 10 })).toContain('类型不支持')
  expect(attachmentError({ type: '', size: maxAttachmentBytes + 1 })).toContain('超过 20MB')
  expect(attachmentError({ type: '', size: maxAttachmentBytes })).toBe('')
  expect(attachmentError({ type: '', size: 0 })).toContain('为空')
  for (const [status, message] of [
    [413, '超过 20MB'],
    [500, '服务端错误'],
  ] as const) {
    const promise = uploadAttachment(new File(['pdf'], 'a.pdf'), vi.fn())
    XHR.last.finish(status, '<html>error</html>')
    await expect(promise).rejects.toThrow(message)
  }
})
it('保存和列表仅接受安全链接，列表异步取得原始文件名', async () => {
  for (const bad of [
    'javascript:alert(1)',
    'data:text/html,x',
    '//example.com/a',
    '/foo',
    '/api/files/../x',
    'https://u:p@example.com/x',
  ]) {
    expect(safeFileURL(bad)).toBe('')
    expect(
      validateObject({ fields: [field] } as Model, { attachment: bad }, true).attachment,
    ).toContain('http/https')
    expect(renderFileLink(bad)).toBe('—')
  }
  const external = renderFileLink('https://example.com/manual.pdf?x=1') as HTMLAnchorElement
  expect(external.textContent).toContain('manual.pdf')
  const uploaded = renderFileLink(url) as HTMLAnchorElement
  await flush()
  expect(uploaded.textContent).toContain('操作手册.pdf')
  expect(uploaded.download).toBe('')
  expect(fileName('https://example.com/a%20b.pdf')).toBe('a b.pdf')
})
