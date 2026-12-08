import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import InlineFieldDialog from './InlineFieldDialog.vue'
import type { Field, Row } from '../../api'
import { uploadImage } from '../common/imageUpload'
vi.mock('../../api', async (original) => ({
  ...(await original<object>()),
  api: vi.fn().mockResolvedValue({
    rows: [
      { value: 'A', description: '甲' },
      { value: 'B', description: '乙' },
    ],
    total: 2,
  }),
}))
vi.mock('../common/imageUpload', async (original) => ({
  ...(await original<object>()),
  uploadImage: vi.fn(),
}))
vi.stubGlobal(
  'ResizeObserver',
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
)
let app: App
let host: HTMLElement
const flush = () => new Promise((r) => setTimeout(r, 0))
afterEach(() => {
  app?.unmount()
  host?.remove()
  document.querySelectorAll('.arco-modal-container').forEach((n) => n.remove())
})
async function mount(extra: Partial<Field>, value: unknown) {
  const field = {
    key: 'value',
    label: '内容',
    type: 'text',
    physical: true,
    obtain: 'byPage',
    mask: '1111111111',
    modifiable: true,
    ...extra,
  } as Field
  const row = { id: 1, value } as Row
  const confirm = vi.fn(),
    cancel = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(InlineFieldDialog, { field, record: row, onConfirm: confirm, onCancel: cancel }),
  ).use(ArcoVue)
  app.mount(host)
  await flush()
  await nextTick()
  return { row, confirm, cancel }
}
function button(text: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('.arco-modal button')].find(
    (b) => b.textContent?.trim() === text,
  )!
}
it('reuses option controls, confirms CSV and cancels without altering the row', async () => {
  const { row, confirm, cancel } = await mount(
    { option_group: 1, display_type: 'checkbox-group' },
    'A',
  )
  const checks = [...document.querySelectorAll<HTMLInputElement>('.arco-checkbox input')]
  expect(checks).toHaveLength(2)
  checks[1]!.click()
  await nextTick()
  expect(row.value).toBe('A')
  button('取消').click()
  await nextTick()
  expect(cancel).toHaveBeenCalledOnce()
  expect(confirm).not.toHaveBeenCalled()
  button('确定').click()
  await flush()
  expect(confirm).toHaveBeenCalledWith('A,B')
})
it('reuses image upload and confirms its URL only after the upload completes', async () => {
  const url = '/api/files/0123456789abcdef0123456789abcdef'
  vi.mocked(uploadImage).mockResolvedValue(url)
  const { row, confirm } = await mount({ display_type: 'image' }, null)
  const input = document.querySelector<HTMLInputElement>('input[type=file]')!
  const file = new File(['png'], 'a.png', { type: 'image/png' })
  Object.defineProperty(input, 'files', { value: [file] })
  input.dispatchEvent(new Event('change'))
  await flush()
  expect(uploadImage).toHaveBeenCalledWith(file, expect.any(Function))
  expect(row.value).toBeNull()
  button('确定').click()
  await flush()
  expect(confirm).toHaveBeenCalledWith(url)
})
