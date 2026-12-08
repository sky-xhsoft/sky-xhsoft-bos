import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import SubsystemPage from './SubsystemPage.vue'
import type { MenuItem } from '../../api'

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
})

const item = (table: string, label: string): MenuItem => ({
  subsystem_id: 1,
  subsystem: '系统管理',
  module: 1,
  category_id: 9,
  category: '元数据层',
  table,
  label,
})

async function mount(url: string) {
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({
    render: () =>
      h(SubsystemPage, {
        module: { id: 1, name: '系统管理', tag: 'SYSTEM', icon: '', link: '', url },
        items: [item('sys_table', '表'), item('sys_column', '字段')],
        accordions: [],
      }),
  })
  app.use(Arco)
  app.mount(host)
  for (let i = 0; i < 4; i++) await nextTick()
}

it('shows the configured web link as a safe external link', async () => {
  await mount('https://crm.example.org/')
  const link = host!.querySelector<HTMLAnchorElement>('.subsystem-open')!
  expect(link.getAttribute('href')).toBe('https://crm.example.org/')
  expect(link.getAttribute('rel')).toContain('noopener')
  expect(host!.textContent).toContain('来自子系统配置')
})

it('says so when no web link is configured', async () => {
  await mount('')
  expect(host!.querySelector('.subsystem-open')).toBeNull()
  expect(host!.textContent).toContain('该子系统还没有网页链接')
})

it('opens a function group entry through the app navigation event', async () => {
  await mount('')
  const opened: string[] = []
  const listener = (event: Event) => opened.push((event as CustomEvent<string>).detail)
  window.addEventListener('xhsky-navigate', listener)
  ;[...host!.querySelectorAll<HTMLButtonElement>('.subsystem-tile')]
    .find((b) => b.textContent?.trim() === '表')!
    .click()
  window.removeEventListener('xhsky-navigate', listener)
  expect(opened).toEqual(['sys_table'])
})
