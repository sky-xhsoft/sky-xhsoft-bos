import { createApp, nextTick, type Component, type FunctionalComponent } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import DuplicateRules from './DuplicateRules.vue'
import RecordMerge from './RecordMerge.vue'
import { checkDuplicates } from './checkDuplicates'
import { Modal } from '@arco-design/web-vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('@arco-design/web-vue', () => ({ Modal: { info: vi.fn(), confirm: vi.fn() } }))
afterEach(() => vi.resetAllMocks())
const ModalStub: FunctionalComponent = (_, { slots }) => slots.default?.()
function mount(component: Component, props: Record<string, unknown>, host: HTMLElement) {
  const app = createApp(component, props)
  app.component('AModal', ModalStub)
  app.mount(host)
  return app
}
async function click(host: HTMLElement, title: string) {
  const btn = [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === title)
  expect(btn).toBeTruthy()
  btn!.click()
  await Promise.resolve()
  await nextTick()
}
it('edits a field group through its owning form and preserves the draft version', async () => {
  const host = document.createElement('div')
  const app = mount(DuplicateRules, { table: 'sys_table', id: 42 }, host)
  const draft = {
    version: '5',
    definition: { groups: [{ mode: 'all', effect: 'warn', fields: { name: 'fold' } }] },
  }
  vi.mocked(api).mockResolvedValue(draft)
  await click(host, '查重规则')
  const select = host.querySelectorAll('select')[1]!
  select.value = 'block'
  select.dispatchEvent(new Event('change'))
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/42/duplicate-rules/match', 'PUT', {
    version: '5',
    definition: { groups: [{ mode: 'all', effect: 'block', fields: { name: 'fold' } }] },
  })
  app.unmount()
})
it('requires another preview after a field choice changes and sends its version on confirmation', async () => {
  const host = document.createElement('div')
  const app = mount(RecordMerge, { table: 'accounts', ids: [1, 2] }, host)
  const result = {
    source: 2,
    target: 1,
    fields: { name: { source: 's', target: 't', policy: 'choose', choice: 'target' } },
    links: [],
    version: 'v1',
  }
  vi.mocked(api)
    .mockResolvedValueOnce(result)
    .mockResolvedValueOnce({
      ...result,
      fields: { name: { ...result.fields.name, choice: 'source' } },
      version: 'v2',
    })
    .mockResolvedValueOnce(result)
  await click(host, '生成预览')
  const pick = host.querySelector<HTMLSelectElement>('[aria-label=name]')!
  pick.value = 'source'
  pick.dispatchEvent(new Event('change'))
  await nextTick()
  expect(host.textContent).not.toContain('确认合并并归档来源')
  await click(host, '生成预览')
  await click(host, '确认合并并归档来源')
  expect(api).toHaveBeenLastCalledWith('/duplicates/accounts/execute', 'POST', {
    source: 2,
    target: 1,
    choices: { name: 'source' },
    version: 'v2',
  })
  app.unmount()
})
it('stops a blocked save and asks for confirmation on a warning', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce({ ids: [7], block: true })
    .mockResolvedValueOnce({ ids: [7], block: false })
  expect(await checkDuplicates('accounts', 1, {})).toBe(false)
  expect(Modal.info).toHaveBeenCalledOnce()
  vi.mocked(Modal.confirm).mockImplementationOnce((options) => {
    options.onCancel?.()
    return {} as ReturnType<typeof Modal.confirm>
  })
  expect(await checkDuplicates('accounts', 1, {})).toBe(false)
})

it('shows the actual owning-form definition without field write controls', async () => {
  const host = document.createElement('div')
  const app = mount(DuplicateRules, { table: 'sys_column', id: 42 }, host)
  vi.mocked(api).mockResolvedValue({
    version: '5',
    definition: { groups: [{ mode: 'all', effect: 'block', fields: { name: 'fold' } }] },
  })
  await click(host, '查重规则')
  expect(host.textContent).toContain('name · 忽略大小写')
  expect(host.textContent).toContain('全部匹配 · 阻断')
  expect(host.textContent).toContain('整表配置，只读')
  expect(host.querySelector('input, select')).toBeNull()
  expect(host.textContent).not.toContain('保存草稿')
  expect(api).toHaveBeenCalledTimes(1)
  app.unmount()
})
