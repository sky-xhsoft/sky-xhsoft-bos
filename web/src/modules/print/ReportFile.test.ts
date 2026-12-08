import Arco from '@arco-design/web-vue'
import { createApp, h, ref } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api, type Field, type Model } from '../../api'
import { extensionContext, type ExtensionContext } from '../../views/extensionContext'
import ReportFile from './ReportFile.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))

const file = {
  filename: 'contact-list.jrxml',
  size_bytes: 183,
  modified_at: '2026-11-19T12:00:00Z',
}
const path = '/bc/templates/179403/file'
const host = document.createElement('div')
let app: ReturnType<typeof createApp> | undefined

function mount(readonly = false, table = 're_v_cxtab', mask = 'QM') {
  const original = ref<Record<string, unknown>>({})
  const model = ref({
    name: table,
    report_role: table === 're_report' ? 'print.report' : 'report.definition',
    ui: { file_field: 'custom_attachment' },
    mask,
    fields: [
      {
        key: 'custom_attachment',
        mask: '1010001001',
        modifiable: true,
      } as Field,
    ],
  } as unknown as Model)
  const refresh = vi.fn(() => (original.value = {}))
  const editor = {
    original,
    current: ref({ id: 179403, table }),
    form: ref({}),
    model,
    viewOnly: ref(false),
    dirty: ref(false),
    loading: ref(false),
    saving: ref(false),
    refresh,
  }
  app = createApp({ render: () => h(ReportFile, { id: 179403, table, readonly }) })
  app.provide(extensionContext, { editor, locked: ref(false) } as unknown as ExtensionContext)
  document.body.append(host)
  app.use(Arco).mount(host)
  return editor
}

function button(label: string) {
  return [...host.querySelectorAll('button')].find(
    (element) => element.textContent?.trim() === label,
  )
}

afterEach(() => {
  app?.unmount()
  host.remove()
  vi.resetAllMocks()
})

it('shows stored metadata, downloads the real file and previews the XML as literal text', async () => {
  const xml = '<jasperReport><text>&lt;script&gt;</text></jasperReport>'
  vi.mocked(api).mockResolvedValueOnce({ file }).mockResolvedValueOnce({ content: xml })
  mount()
  await vi.waitFor(() => expect(host.textContent).toContain(file.filename))
  expect(host.textContent).toContain('183 B')
  expect(host.textContent).toContain('修改于 2026-11-19 20:00:00')
  expect(host.querySelector('a[download]')?.getAttribute('href')).toBe('/api' + path)
  expect(button('替换')).toBeDefined()
  expect(button('删除')).toBeUndefined()
  button('预览')!.click()
  await vi.waitFor(() =>
    expect(document.querySelector('pre.bc-file-source')?.textContent).toBe(xml),
  )
  expect(document.querySelector('.bc-file-source > *')).toBeNull()
  expect(api).toHaveBeenLastCalledWith(path + '?view=preview', 'GET', undefined, expect.anything())
})

it('offers an Arco upload button when the metadata response has no file', async () => {
  vi.mocked(api).mockResolvedValue({ file: null })
  mount()
  await vi.waitFor(() => expect(host.textContent).toContain('未上传'))
  expect(button('上传')).toBeDefined()
  expect(button('预览')).toBeUndefined()
  expect(host.querySelector('a[download]')).toBeNull()
  expect(button('删除')).toBeUndefined()
})

it('stops reading attachments when the editor jumps to another table', async () => {
  vi.mocked(api).mockResolvedValue({ file })
  const editor = mount()
  await vi.waitFor(() => expect(button('预览')).toBeDefined())
  vi.mocked(api).mockClear()
  editor.current.value = { id: 10010, table: 'sys_table' }
  editor.original.value = {}
  await vi.waitFor(() => expect(button('预览')).toBeUndefined())
  expect(api).not.toHaveBeenCalled()
})

it.each([
  [true, 'QM'],
  [false, 'Q'],
])('limits read-only records to view and download (%s, %s)', async (readonly, mask) => {
  vi.mocked(api).mockResolvedValue({ file })
  mount(readonly, 're_report', mask)
  await vi.waitFor(() => expect(button('预览')).toBeDefined())
  expect(host.querySelector('a[download]')?.getAttribute('href')).toBe(
    '/api/bc/reports/179403/file',
  )
  expect(host.querySelector('input[type=file]')).toBeNull()
  expect(button('按主模板更新')).toBeUndefined()
  expect(button('删除')).toBeUndefined()
})

it('replaces the attachment and reloads the metadata after refreshing the record', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce({ file })
    .mockResolvedValueOnce({ warnings: [] })
    .mockResolvedValueOnce({ file: { ...file, filename: 'replacement.jrxml', size_bytes: 256 } })
  const editor = mount()
  await vi.waitFor(() => expect(button('替换')).toBeDefined())
  editor.dirty.value = true
  await vi.waitFor(() => expect(button('替换')?.disabled).toBe(true))
  editor.dirty.value = false
  await vi.waitFor(() => expect(button('替换')?.disabled).toBe(false))
  const input = host.querySelector<HTMLInputElement>('input[type=file]')!
  const xml = '<jasperReport/>'
  const replacement = Object.assign(new File([xml], 'replacement.jrxml'), { text: async () => xml })
  Object.defineProperty(input, 'files', { value: [replacement] })
  input.dispatchEvent(new Event('change'))
  await vi.waitFor(() => expect(host.textContent).toContain('replacement.jrxml'))
  expect(api).toHaveBeenNthCalledWith(2, path, 'PUT', {
    filename: 'replacement.jrxml',
    content: xml,
  })
  expect(editor.refresh).toHaveBeenCalledOnce()
  expect(host.textContent).toContain('256 B')
  expect(host.textContent).toContain('定义文件已上传')
  expect(button('删除')).toBeUndefined()
})
