import { createApp, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import { playAlertSound } from '../../components/common/alertSound'
import UserSettings from './UserSettings.vue'
import { feedTabs } from './notificationTabs'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../../components/common/alertSound', () => ({ playAlertSound: vi.fn() }))
vi.mock('./NotificationSources.vue', () => ({ default: { render: () => null } }))

const definition = (name: string, extra: Record<string, unknown>) => ({
  name,
  label: name + '标签',
  type: 'S',
  length: 20,
  required: true,
  default: '',
  comments: name + '备注',
  ...extra,
})
const options = {
  groups: [
    { key: 'g1', title: '分组一', hint: '分组一提示' },
    { key: 'g2', title: '分组二', hint: '分组二提示' },
    { key: 'empty', title: '空分组', hint: '' },
  ],
  definitions: [
    definition('B', { group_key: 'g2', unit: '秒' }),
    definition('A', { group_key: 'g1', display_type: 'check', choices: { N: '否', Y: '是' } }),
    definition('S', {
      group_key: 'g1',
      display_type: 'sound',
      hint: '可点击试听。',
      choices: { off: '关闭', sound2: '声音2' },
    }),
  ],
  values: { A: 'Y', B: '300', S: 'sound2' },
  sources: {},
  version: 1,
}
let app: App | undefined
afterEach(() => {
  app?.unmount()
  document.body.innerHTML = ''
  vi.resetAllMocks()
})

it('按服务端分组、单位、提示和显示类型渲染个人选项', async () => {
  vi.mocked(api).mockResolvedValue(options)
  const host = document.createElement('div')
  document.body.append(host)
  app = createApp(UserSettings).use(Arco)
  app.mount(host)
  await nextTick()
  ;[...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === '设置')!.click()
  await vi.waitFor(() => expect(document.querySelector('.c-settings')).not.toBeNull())
  const groups = [...document.querySelectorAll('.c-settings-group[data-group] h3')].map(
    (h) => h.textContent,
  )
  expect(groups).toEqual(['分组一', '分组二', '账户安全'])
  const first = document.querySelector('[data-group="g1"]')!
  await vi.waitFor(() =>
    expect(first.querySelector('[role="switch"]')?.getAttribute('aria-checked')).toBe('true'),
  )
  expect(first.textContent).toContain('分组一提示')
  expect(first.querySelector('[role="switch"]')?.getAttribute('aria-label')).toBe('A标签')
  expect(first.textContent).toContain('A备注')
  expect(first.textContent).toContain('可点击试听。')
  expect(first.textContent).not.toContain('S备注')
  ;[...first.querySelectorAll('button')].find((b) => b.textContent?.trim() === '试听')!.click()
  expect(playAlertSound).toHaveBeenCalledWith('sound2')
  expect(document.querySelector('[data-group="g2"] .arco-input-suffix')?.textContent?.trim()).toBe(
    '秒',
  )
  expect(document.querySelector('.c-settings-link.active')?.textContent?.trim()).toBe('分组一')
})

it('通知分类标签与空状态文字只取自发布的来源', () => {
  expect(feedTabs(undefined)).toEqual([])
  expect(feedTabs([{ key: 'job', title: '任务', empty_text: '没有任务' }])).toEqual([
    { key: 'job', title: '任务', empty: '没有任务' },
  ])
})
