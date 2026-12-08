import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ReferencePicker from './ReferencePicker.vue'
import { api, type Field } from '../../api'

vi.mock('../../api', () => ({ api: vi.fn() }))
let app: App
let host: HTMLDivElement
afterEach(async () => {
  app?.unmount()
  host?.remove()
  await nextTick()
  vi.mocked(api).mockReset()
  vi.unstubAllGlobals()
})
it('shows full field NAME and description in the lookup without a published reference model', async () => {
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
  vi.mocked(api).mockResolvedValue([{ id: 181024, ak: 'DEMO_CONTACT.NAME', label: '姓名' }])
  const confirm = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ReferencePicker, {
      visible: true,
      field: { key: 'sys_column_id', label: '字段', reference: 18033 } as Field,
      onConfirm: confirm,
    }),
  ).use(Arco)
  app.mount(host)
  await nextTick()
  await nextTick()
  await nextTick()
  const row = document.querySelector<HTMLElement>(
    '.reference-picker .arco-table-body tbody .arco-table-tr',
  )!
  expect(row.textContent).toContain('DEMO_CONTACT.NAME · 姓名')
  row.click()
  expect(confirm).toHaveBeenCalledExactlyOnceWith(181024)
})
