import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { api } from '../../api'
import FormPrintBindings from './FormPrintBindings.vue'

vi.mock('../../components/common/ReferenceField.vue', () => ({ default: () => null }))
vi.mock('../../api', () => ({ api: vi.fn() }))
function mount() {
  const host = document.createElement('div')
  const app = createApp(FormPrintBindings, { id: 113 })
  app.mount(host)
  return { host, app }
}
it('edits a disabled generation binding and sends its original revision on save', async () => {
  const b = {
    id: 9,
    use_kind: 'generate',
    template_kind: 'grid',
    template_id: 21,
    relation_id: null,
    style_ref: 20,
    column_source: 'template',
    priority: 4,
    is_default: false,
    isactive: 'N',
    version: '53',
  }
  vi.mocked(api).mockResolvedValue({
    bindings: [b],
    references: { re_print_template: { reference: 12 } },
  })
  const { host, app } = mount()
  async function settle() {
    await Promise.resolve()
    await nextTick()
    await nextTick()
  }
  host.querySelector('button')!.click()
  await settle()
  expect(host.textContent).toContain('列表自动生成')
  host.querySelector('fieldset button')!.dispatchEvent(new MouseEvent('click'))
  await settle()
  const active = host.querySelector<HTMLInputElement>('[type=checkbox]')!
  active.checked = true
  active.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
  host.querySelector('form')!.dispatchEvent(new Event('submit'))
  await settle()
  expect(api).toHaveBeenCalledWith('/forms/113/print-bindings', 'PUT', { ...b, isactive: 'Y' })
  app.unmount()
})

it('folds inherited candidates and allows a previously imported row to become an override', async () => {
  vi.mocked(api).mockReset()
  const inherited = {
    id: 8,
    use_kind: 'object',
    template_kind: 'report',
    template_id: 21,
    relation_id: null,
    style_ref: null,
    priority: 4,
    is_default: false,
    column_source: 'published',
    isactive: 'Y',
    inherited: true,
    version: '54',
  }
  vi.mocked(api).mockResolvedValue({ bindings: [inherited], references: {} })
  const { host, app } = mount()
  try {
    host.querySelector('button')!.click()
    await vi.waitFor(() => expect(host.textContent).toContain('暂无本表专属覆盖'))
    const details = host.querySelector('details')!
    expect(details.open).toBe(false)
    expect(details.textContent).toContain('本表沿用 · 对象')
    details.open = true
    details.querySelector('button')!.click()
    await nextTick()
    host.querySelector('form')!.dispatchEvent(new Event('submit'))
    await vi.waitFor(() =>
      expect(api).toHaveBeenCalledWith('/forms/113/print-bindings', 'PUT', inherited),
    )
  } finally {
    app.unmount()
  }
})
