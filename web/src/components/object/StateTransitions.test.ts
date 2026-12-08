import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import StateTransitions from './StateTransitions.vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.resetAllMocks())
async function click(host: HTMLElement, text: string) {
  const button = [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!
  button.click()
  await Promise.resolve()
  await nextTick()
}
it('submits the offered target, source and version only after confirmation', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce({
      source: 'A',
      version: '13',
      choices: [{ code: 'finish', target: 'B', confirmation: '完成？' }],
    })
    .mockResolvedValueOnce({})
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  const host = document.createElement('div')
  const app = createApp(StateTransitions, { table: 'example', id: 9, dirty: false })
  app.mount(host)
  await click(host, '状态流转')
  await click(host, 'finish → B')
  expect(api).toHaveBeenCalledTimes(1)
  await click(host, 'finish → B')
  expect(api).toHaveBeenLastCalledWith('/data/example/9/transitions', 'POST', {
    source: 'A',
    version: '13',
    target: 'B',
    code: 'finish',
    confirmed: true,
  })
  confirm.mockRestore()
  app.unmount()
})
