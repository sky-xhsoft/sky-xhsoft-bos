import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick, ref, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import WorkflowActions from './WorkflowActions.vue'
import { api, type Model, type ObjectView } from '../../api'
import { extensionContext, type ExtensionContext } from '../../views/extensionContext'
vi.mock('../../api', async (original) => ({
  ...(await original<typeof import('../../api')>()),
  api: vi.fn(),
}))
let app: App | undefined
let host: HTMLDivElement | undefined
const flush = async () => {
  await Promise.resolve()
  await nextTick()
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.resetAllMocks()
})
function mount(mask = 'AMVQS') {
  const state = {
    current: ref<ObjectView>({ table: 'au_process_tpl', id: 1 }),
    model: ref({ mask } as Model),
    form: ref<Record<string, unknown>>({ version: 1, status: 1, isactive: 'Y' }),
    error: ref(''),
    dirty: ref(false),
    saving: ref(false),
    loading: ref(false),
    save: vi.fn().mockResolvedValue(true),
    refresh: vi.fn(),
    back: vi.fn(),
  }
  const locked = ref(false)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(WorkflowActions)
  app.use(Arco)
  app.provide(extensionContext, { editor: state, locked } as unknown as ExtensionContext)
  app.mount(host)
  return { ...state, locked }
}
describe('workflow object extension', () => {
  it('loads existing failed execution on mount, locks editing and exposes retry according to MASK', async () => {
    vi.mocked(api).mockResolvedValue({
      document: {},
      phases: [{ round: 2, state: 'A' }],
      execution: { state: 'failed' },
    })
    const context = mount()
    await flush()
    expect(api).toHaveBeenCalledWith('/d/documents/au_process_tpl/1')
    expect(context.locked.value).toBe(true)
    expect(host!.textContent).toContain('重试提交程序')
    expect(host!.textContent).toContain('查看审批与批注')
    expect(host!.textContent).not.toContain('创建工作流')
    context.model.value = { mask: 'Q' } as Model
    await flush()
    expect(host!.textContent).not.toContain('重试提交程序')
  })
  it('locks a pending phase even when protected status and round_no fields are absent', async () => {
    vi.mocked(api).mockResolvedValue({
      document: {},
      phases: [{ state: 'W', round: 1 }],
      execution: null,
    })
    const context = mount()
    delete context.form.value.status
    await flush()
    expect(context.locked.value).toBe(true)
    expect(host!.textContent).not.toContain('提交')
    expect(host!.textContent).toContain('查看审批与批注')
  })
  it('ignores stale detail responses and releases the lock after refreshed successful execution', async () => {
    let stale!: (value: unknown) => void
    vi.mocked(api).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          stale = resolve
        }),
    )
    vi.mocked(api).mockResolvedValue({
      document: { round_no: 1 },
      execution: { state: 'succeeded' },
    })
    const context = mount()
    context.form.value = { version: 2, status: 3, isactive: 'Y' }
    await flush()
    expect(context.locked.value).toBe(true)
    context.form.value = { version: 3, status: 1, isactive: 'Y' }
    await flush()
    stale({ document: { round_no: 1 }, execution: { state: 'failed' } })
    await flush()
    expect(context.locked.value).toBe(false)
    expect(host!.textContent).not.toContain('重试提交程序')
    expect(host!.textContent).toContain('创建工作流')
  })
})
