import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import ExportDirectoryCard from './ExportDirectoryCard.vue'

const apiMock = vi.hoisted(() => vi.fn())
vi.mock('../../api', () => ({ api: apiMock }))

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
  apiMock.mockReset()
})

it('首页导出目录模块只显示最近5个文件，可下载，并显示空间用量', async () => {
  const files = Array.from({ length: 6 }, (_, i) => ({
    id: `f${i}`,
    filename: `导出-${i}.xlsx`,
    description: '',
    size: 2048,
    created_at: '2026-11-21T10:00:00Z',
  }))
  apiMock.mockResolvedValue({ files, quota: 1024 * 1024, used: 1024 })
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({ render: () => h(ExportDirectoryCard) })
  app.use(Arco)
  app.mount(host)
  for (let i = 0; i < 5; i++) await nextTick()

  expect(apiMock).toHaveBeenCalledWith('/a/exports')
  expect(host.textContent).toContain('导出-0.xlsx')
  expect(host.textContent).toContain('导出-4.xlsx')
  expect(host.textContent).not.toContain('导出-5.xlsx')
  expect(
    host.querySelector<HTMLAnchorElement>('a[download="导出-0.xlsx"]')?.getAttribute('href'),
  ).toBe('/api/a/files/f0')
  expect(host.textContent).toContain('已用 1.00 KB')
  expect(host.textContent).toContain('查看全部')
})
