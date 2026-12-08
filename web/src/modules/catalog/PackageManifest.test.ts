import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import PackageManifest from './PackageManifest.vue'

const request = vi.hoisted(() => vi.fn())
vi.mock('../../api', () => ({ api: request }))
let dispose = () => {}
afterEach(() => {
  dispose()
  vi.resetAllMocks()
})
async function settle() {
  for (let i = 0; i < 8; i++) await nextTick()
}
function mount() {
  const root = document.createElement('div')
  const app = createApp(PackageManifest)
  app.mount(root)
  dispose = () => app.unmount()
  return root
}
function click(root: HTMLElement, label: string) {
  const button = [...root.querySelectorAll('button')].find((el) => el.textContent?.trim() === label)
  expect(button).toBeTruthy()
  button!.click()
}
function input(root: HTMLElement, label: string, value: string) {
  const wrapper = [...root.querySelectorAll('label')].find((el) =>
    el.textContent?.trim().startsWith(label),
  )
  const field = wrapper?.querySelector('input, select, textarea') as HTMLInputElement
  field.value = value
  field.dispatchEvent(new Event(field.tagName === 'SELECT' ? 'change' : 'input'))
}
it('authors role slots without publishing the local target identity', async () => {
  const root = mount()
  request
    .mockResolvedValueOnce({
      form: { phase: 'define', columns: ['name'], required: ['name'], links: null, capture: true },
      group: { phase: 'authorize', columns: [], required: [], links: null, capture: false },
    })
    .mockResolvedValue([])
  const details = root.querySelector('details')!
  details.open = true
  details.dispatchEvent(new Event('toggle'))
  await settle()
  input(root, '包稳定键', 'demo.roles')
  click(root, '添加条目')
  await settle()
  input(root, '类型', 'group')
  input(root, '稳定键', 'reviewer')
  click(root, '应用条目')
  await settle()
  input(root, '目标租户组 ID', '82')
  click(root, '保存清单草稿')
  await settle()
  const draft = request.mock.calls.find(([url]) => url.endsWith('/save'))!
  expect(draft[2]).toMatchObject({
    manifest: {
      key: 'demo.roles',
      version: 1,
      items: [{ key: 'reviewer', type: 'group', phase: 'authorize' }],
    },
  })
  expect(JSON.stringify(draft[2])).not.toContain('82')
  request.mockResolvedValueOnce({ installed: true })
  click(root, '安装到当前租户并发布')
  await settle()
  expect(request).toHaveBeenCalledWith('/b/packages/install', 'POST', {
    ...draft[2],
    bindings: { reviewer: 82 },
  })
  expect(root.textContent).toContain('安装成功')
})
it('keeps a malformed imported file out of the editor', async () => {
  const root = mount()
  const field = root.querySelector('input[type=file]') as HTMLInputElement
  Object.defineProperty(field, 'files', {
    value: [
      {
        size: 1024,
        text: async () =>
          JSON.stringify({ format: 'xhsky-package-v1', content: '{}', sha256: 'bad' }),
      },
    ],
  })
  field.dispatchEvent(new Event('change'))
  await vi.waitFor(() => expect(root.textContent).toContain('SHA-256 校验失败'))
  expect(request.mock.calls.filter(([, method]) => method === 'POST')).toHaveLength(0)
})
