import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App, type Component } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Field } from '../../api'
import FieldControl from './FieldControl.vue'
import { safeImageURL } from './imageURL'
import { imageFileError, maxImageBytes, uploadImage } from './imageUpload'

vi.mock('../../api', async (original) => ({
  ...(await original<object>()),
  api: vi.fn().mockResolvedValue([]),
  csrfToken: () => 'token-1',
}))

const fileURL = '/api/files/0123456789abcdef0123456789abcdef'

// A minimal XMLHttpRequest whose responses the test sets.
class FakeXHR {
  static last: FakeXHR
  static respond: { status: number; body: string } = { status: 200, body: '' }
  method = ''
  url = ''
  headers: Record<string, string> = {}
  withCredentials = false
  status = 0
  responseText = ''
  body: FormData | undefined
  upload: {
    onprogress?: (e: { lengthComputable: boolean; loaded: number; total: number }) => void
  } = {}
  onload?: () => void
  onerror?: () => void
  open(method: string, url: string) {
    this.method = method
    this.url = url
  }
  setRequestHeader(name: string, value: string) {
    this.headers[name] = value
  }
  send(body: FormData) {
    this.body = body
    FakeXHR.last = this
    queueMicrotask(() => {
      this.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 2 })
      this.status = FakeXHR.respond.status
      this.responseText = FakeXHR.respond.body
      this.onload?.()
    })
  }
}

let app: App | undefined
let host: HTMLDivElement | undefined
beforeEach(() => {
  vi.stubGlobal('XMLHttpRequest', FakeXHR)
  FakeXHR.respond = { status: 200, body: JSON.stringify({ url: fileURL }) }
})
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.unstubAllGlobals()
  document.querySelectorAll('.arco-modal-container').forEach((n) => n.remove())
})
async function mount(component: Component, props: object) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(component, props)).use(ArcoVue)
  app.mount(host)
  await nextTick()
}
const flush = () => new Promise((r) => setTimeout(r, 0))
const photo: Field = {
  id: 1,
  key: 'photo',
  original: 'PHOTO',
  label: '照片',
  type: 'text',
  display_type: 'image',
  max_length: 255,
  mask: '1111111111',
  modifiable: true,
  obtain: 'byPage',
  physical: true,
  required: false,
  default: null,
}
const png = (size = 8) => new File([new Uint8Array(size)], 'a.png', { type: 'image/png' })

it('accepts uploaded file addresses as images', () => {
  expect(safeImageURL(fileURL)).toBe(fileURL)
  expect(safeImageURL('/api/files/../x')).toBe('/api/files/../x') // still same-site; server rejects on save
  expect(safeImageURL('javascript:alert(1)')).toBe('')
})

it('checks type and size in Chinese before uploading', async () => {
  expect(imageFileError({ type: 'image/svg+xml', size: 10 })).toContain('格式不支持')
  expect(imageFileError({ type: 'text/html', size: 10 })).toContain('格式不支持')
  expect(imageFileError({ type: 'image/png', size: maxImageBytes + 1 })).toContain('超过 5MB')
  expect(imageFileError({ type: 'image/jpeg', size: 0 })).toBe('图片文件为空')
  expect(imageFileError({ type: '', size: 10 })).toBe('')
  expect(imageFileError({ type: 'image/webp', size: maxImageBytes })).toBe('')

  const progress = vi.fn()
  await expect(uploadImage(png(), progress)).resolves.toBe(fileURL)
  expect(FakeXHR.last.method).toBe('POST')
  expect(FakeXHR.last.url).toBe('/api/files')
  expect(FakeXHR.last.headers['X-XHSKY-CSRF']).toBe('token-1')
  expect((FakeXHR.last.body!.get('file') as File).name).toBe('a.png')
  expect(progress).toHaveBeenCalledWith(50)

  FakeXHR.respond = {
    status: 415,
    body: JSON.stringify({ error: '只支持 PNG、JPEG、GIF、WebP 图片' }),
  }
  await expect(uploadImage(png())).rejects.toThrow('只支持 PNG')
  FakeXHR.respond = { status: 413, body: '<html>Request Entity Too Large</html>' }
  await expect(uploadImage(png())).rejects.toThrow('超过 5MB')
})

it('uploads from the button input, shows the thumbnail and clears', async () => {
  const update = vi.fn()
  await mount(FieldControl, { field: photo, modelValue: '', 'onUpdate:modelValue': update })
  expect(host!.textContent).toContain('上传图片')
  expect(host!.querySelector('img')).toBeNull()
  const input = host!.querySelector<HTMLInputElement>('input[type=file]')!
  expect(input.accept).toContain('image/png')
  Object.defineProperty(input, 'files', { value: [png()], configurable: true })
  input.dispatchEvent(new Event('change'))
  await flush()
  expect(update).toHaveBeenLastCalledWith(fileURL)

  app!.unmount()
  host!.remove()
  update.mockClear()
  await mount(FieldControl, { field: photo, modelValue: fileURL, 'onUpdate:modelValue': update })
  expect(host!.querySelector('img')!.getAttribute('src')).toBe(fileURL)
  // The address stays editable by hand.
  expect(host!.querySelector<HTMLInputElement>('input[aria-label="照片"]')!.value).toBe(fileURL)
  const clear = Array.from(host!.querySelectorAll('button')).find(
    (b) => b.textContent?.trim() === '清除',
  )!
  clear.click()
  expect(update).toHaveBeenLastCalledWith('')
})

it('shows a Chinese error for unsupported files and does not change the value', async () => {
  const update = vi.fn()
  await mount(FieldControl, { field: photo, modelValue: '', 'onUpdate:modelValue': update })
  const input = host!.querySelector<HTMLInputElement>('input[type=file]')!
  Object.defineProperty(input, 'files', {
    value: [new File(['<svg/>'], 'a.svg', { type: 'image/svg+xml' })],
    configurable: true,
  })
  input.dispatchEvent(new Event('change'))
  await flush()
  expect(update).not.toHaveBeenCalled()
  expect(host!.querySelector('[role=alert]')!.textContent).toContain('格式不支持')
})

it('read-only shows a thumbnail that opens a centered preview', async () => {
  await mount(FieldControl, { field: photo, modelValue: fileURL, readonly: true })
  expect(host!.textContent).not.toContain(fileURL)
  const thumb = host!.querySelector<HTMLButtonElement>('button.image-thumb')!
  thumb.click()
  await flush()
  const preview = document.querySelector<HTMLImageElement>('.image-preview-full')
  expect(preview?.getAttribute('src')).toBe(fileURL)
  expect(document.querySelector('.arco-drawer')).toBeNull()
})

it('list cells show image thumbnails outside list editing', async () => {
  const { ref } = await import('vue')
  const { useListColumns } = await import('../../composables/useListColumns')
  const model = ref({ name: 'demo_contact', mask: 'AM', fields: [photo] })
  const layout = ref({ selections: [{ key: 'photo', c: 'PHOTO', d: '照片' }] })
  const state = useListColumns(
    { table: 'demo_contact', readonly: false },
    vi.fn(),
    model as never,
    layout as never,
    ref(false),
    ref({}),
  )
  const def = state.columns.value.find((c) => c.field === 'photo')!
  const render = (value: unknown) =>
    def.cellRenderer({ value, data: { id: 7, photo: value }, valueFormatted: String(value) })
  const cell = render(fileURL) as HTMLButtonElement
  expect(cell.querySelector('img')!.getAttribute('src')).toBe(fileURL)
  expect(cell.getAttribute('aria-label')).toBe('查看大图 照片 7')
  cell.click()
  await flush()
  expect(document.querySelector('.image-preview-full')?.getAttribute('src')).toBe(fileURL)
  // Unsafe values stay text.
  expect(render('javascript:alert(1)')).toBe('javascript:alert(1)')
})
