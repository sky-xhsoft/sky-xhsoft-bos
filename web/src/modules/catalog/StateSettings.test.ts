import { createApp, nextTick } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import { confirmDiscard } from '../../components/common/discard'
import StateSettings from './StateSettings.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../../components/common/discard', () => ({ confirmDiscard: vi.fn() }))
beforeEach(() =>
  vi.mocked(confirmDiscard).mockImplementation((dirty, discard) => {
    if (!dirty) discard()
  }),
)
afterEach(() => vi.resetAllMocks())
function mountSettings() {
  const host = document.createElement('div')
  const app = createApp(StateSettings, { id: 22 })
  app.mount(host)
  return { host, app }
}
async function click(host: HTMLElement, text: string) {
  const button = [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!
  button.click()
  await Promise.resolve()
  await nextTick()
}
it('saves the edited workflow mapping with its draft revision', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce([])
    .mockResolvedValueOnce([
      {
        id: 4,
        version: '31',
        definition: { roles: { status: 'previous' } },
      },
    ])
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce([])
  const { host, app } = mountSettings()
  await click(host, '状态与审批')
  await click(host, '审批映射')
  expect(host.textContent).toContain('1 项字段映射')
  const buttons = [...host.querySelectorAll('button')].filter((b) => b.textContent === '审批映射')
  buttons.at(-1)!.click()
  await nextTick()
  const input = host.querySelector('input')!
  input.value = 'review_status'
  input.dispatchEvent(new Event('input'))
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith('/forms/22/state/workflow', 'PUT', {
    id: 4,
    version: '31',
    definition: { roles: { status: 'review_status' } },
  })
  app.unmount()
})

it('saves the managed submit switch and stage action in the same draft', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce([])
    .mockResolvedValueOnce([])
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce([])
  const { host, app } = mountSettings()
  await click(host, '状态与审批')
  await click(host, '审批映射')
  await click(host, '新增审批映射')
  const checkbox = host.querySelector<HTMLInputElement>('[type=checkbox]')!
  checkbox.checked = true
  checkbox.dispatchEvent(new Event('change', { bubbles: true }))
  await click(host, '添加阶段程序')
  const labelInput = (label: string) =>
    [...host.querySelectorAll('label')]
      .find((el) => el.textContent?.trim() === label)!
      .querySelector('input')!
  for (const [label, value] of [
    ['阶段程序编码', 'site_check'],
    ['受管动作 ID', '39'],
  ] as const) {
    const input = labelInput(label)
    input.value = value
    input.dispatchEvent(new Event('input'))
  }
  await click(host, '保存草稿')
  expect(api).toHaveBeenCalledWith(
    '/forms/22/state/workflow',
    'PUT',
    expect.objectContaining({
      definition: expect.objectContaining({
        managed_submit: true,
        programs: [{ key: 'site_check', action_id: 39, result: 'W' }],
      }),
    }),
  )
  app.unmount()
})

it('keeps an edited state draft until switching sections is confirmed', async () => {
  vi.mocked(api).mockResolvedValue([])
  const { host, app } = mountSettings()
  try {
    await click(host, '状态与审批')
    await click(host, '新增状态模型')
    const input = host.querySelector<HTMLInputElement>('input')!
    input.value = 'stage'
    input.dispatchEvent(new Event('input'))
    await click(host, '流转')
    expect(confirmDiscard).toHaveBeenCalledWith(true, expect.any(Function))
    expect(api).toHaveBeenCalledTimes(1)
    expect(input.value).toBe('stage')

    const confirm = vi
      .mocked(confirmDiscard)
      .mock.calls.find(([dirty, callback]) => dirty === true && typeof callback === 'function')?.[1]
    expect(confirm).toBeTypeOf('function')
    confirm?.()
    await Promise.resolve()
    await nextTick()
    expect(api).toHaveBeenCalledWith('/forms/22/state/transitions')
    expect(host.textContent).toContain('暂无流转')
  } finally {
    app.unmount()
  }
})
