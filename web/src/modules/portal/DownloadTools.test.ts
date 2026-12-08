import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import { api } from '../../api'
import DownloadTools from './DownloadTools.vue'
import { toolIcon, toolLink } from './tools'

vi.mock('../../api', () => ({ api: vi.fn() }))
let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  app = undefined
  host?.remove()
  vi.mocked(api).mockReset()
})
function mount() {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(DownloadTools, {
    source: {
      table: 'custom_tools',
      title: 'name',
      link: 'sys_dw_link',
      icon: 'sys_dw_img',
      active: 'enabled',
      sort: 'position',
    },
  })
  app.component('AButton', (_, { slots }) => h('button', slots.default?.()))
  app.component('AAlert', (_, { slots }) => h('div', slots.default?.()))
  app.mount(host)
}

it('allows HTTP(S) and local paths, rejects executable URLs, credentials and ambiguous URLs', () => {
  for (const value of [
    'https://example.test/tool?a=1#download',
    'http://example.test/tool',
    '/assets/tool.zip',
    '/downloads/%E4%B8%AD%E6%96%87.zip',
  ])
    expect(toolLink(value)).toBe(value)
  for (const value of [
    'javascript:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'vbscript:msgbox(1)',
    '//example.test/tool',
    '/\\example.test/tool',
    'https://admin:secret@example.test/tool',
    'https://example.test/%0a',
    'https://example.test/%5c',
    'https://example.test/%zz',
    'http://',
    'file:///tmp/tool',
    'relative/tool',
    {},
    null,
  ])
    expect(toolLink(value)).toBe('')
})

it('loads only local asset icons and rejects traversal and application endpoints', () => {
  expect(toolIcon('/assets/f-download.svg')).toBe('/assets/f-download.svg')
  for (const icon of [
    '/assets/../api/logout',
    '/assets/%2e%2e/api/logout',
    '/api/logout',
    'https://tracking.example.test/icon.png',
    'data:image/svg+xml,<svg/>',
  ])
    expect(toolIcon(icon)).toBe('')
})

it('uses the shared scoped list API and renders names as text with protected new-tab links', async () => {
  vi.mocked(api).mockResolvedValue({
    total: 2,
    rows: [
      { id: 1, name: '<script>alert(1)</script>', sys_dw_link: '/assets/tool.zip' },
      { id: 2, name: 'unsafe', sys_dw_link: 'javascript:alert(1)' },
    ],
  })
  mount()
  await vi.waitFor(() => expect(host!.querySelectorAll('li')).toHaveLength(2))
  const query = new URL(vi.mocked(api).mock.calls[0]![0], 'https://xhsky.invalid')
  expect(query.pathname).toBe('/data/custom_tools')
  expect(query.searchParams.get('sort')).toBe('position')
  expect(JSON.parse(query.searchParams.get('filter')!)).toEqual({ enabled: 'Y' })
  expect(query.searchParams.get('page_size')).toBe('20')
  expect(host!.textContent).toContain('<script>alert(1)</script>')
  expect(host!.querySelector('script')).toBeNull()
  expect(host!.querySelectorAll('a')).toHaveLength(1)
  const link = host!.querySelector('a')!
  expect(link.getAttribute('target')).toBe('_blank')
  expect(link.getAttribute('rel')).toBe('noopener noreferrer')
  expect(host!.textContent).toContain('链接未配置或不可用')
})

it('clears old links on failure and retries without accepting a late prior response', async () => {
  let resolveOld: (value: unknown) => void = () => undefined
  vi.mocked(api)
    .mockImplementationOnce(() => new Promise((resolve) => (resolveOld = resolve)))
    .mockRejectedValueOnce(new Error('已撤销查看权限'))
    .mockResolvedValueOnce({
      total: 1,
      rows: [{ id: 2, name: 'current', sys_dw_link: '/assets/2.zip' }],
    })
  mount()
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await vi.waitFor(() => expect(host!.textContent).toContain('已撤销查看权限'))
  resolveOld({ total: 1, rows: [{ id: 1, name: 'stale', sys_dw_link: '/assets/stale.zip' }] })
  await nextTick()
  expect(host!.querySelector('a')).toBeNull()
  host!.querySelector('button')!.click()
  await vi.waitFor(() => expect(host!.textContent).toContain('current'))
  expect(host!.textContent).not.toContain('stale')
  window.dispatchEvent(new Event('xhsky-session-expired'))
  await nextTick()
  expect(host!.querySelector('a')).toBeNull()
  expect(host!.textContent).toContain('会话已失效')
})

it('aborts requests on unmount and removes policy listeners', async () => {
  vi.mocked(api).mockImplementation(() => new Promise(() => undefined))
  mount()
  const options = vi.mocked(api).mock.calls[0]![3] as { signal: AbortSignal }
  app!.unmount()
  app = undefined
  expect(options.signal.aborted).toBe(true)
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  expect(api).toHaveBeenCalledTimes(1)
})
