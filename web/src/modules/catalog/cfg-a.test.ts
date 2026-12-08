import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import ConfigIcon from '../../components/common/ConfigIcon.vue'
import { safeImageURL } from '../../components/common/imageURL'
import { searchMenu } from './navigation'

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
})

it('finds aliases by case-insensitive exact or prefix matches, preserving label and table search', () => {
  const base = { subsystem_id: 1, subsystem: '系统', module: 1, category_id: 1, category: '配置' }
  const items = [
    { ...base, table: 'sys_column', label: '字段', aliasname: 'QuickCol' },
    { ...base, table: 'sys_table', label: '表', aliasname: 'Quick' },
    { ...base, table: 'sys_subsystem', label: '子系统', aliasname: '' },
    { ...base, table: 'sys_action', label: '动作' },
  ]
  expect(searchMenu(items, ' qUiCk ').map((item) => item.table)).toEqual([
    'sys_table',
    'sys_column',
  ])
  expect(searchMenu(items, 'QuickC').map((item) => item.table)).toEqual(['sys_column'])
  expect(searchMenu(items, 'uick')).toEqual([])
  expect(searchMenu(items, '子系统').map((item) => item.table)).toEqual(['sys_subsystem'])
  expect(searchMenu(items, 'SYS_ACTION').map((item) => item.table)).toEqual(['sys_action'])
  expect(searchMenu(items, '   ')).toEqual([])
})

it('accepts only HTTP(S) and root-relative image paths', () => {
  for (const value of ['https://example.com/a.png', 'http://example.com/a', '/images/a.svg'])
    expect(safeImageURL(value)).toBe(value)
  for (const value of [
    undefined,
    '',
    'javascript:alert(1)',
    'data:image/png;base64,AAAA',
    'file:///tmp/a',
    'images/a.png',
    '//example.com/a',
    '/\\example.com/a',
    'https://',
    'https://example.com/\na',
  ])
    expect(safeImageURL(value)).toBe('')
})

it('falls back on missing, invalid and failed images and recovers when the URL changes', async () => {
  const src = ref<string>()
  host = document.createElement('div')
  app = createApp(() => h(ConfigIcon, { src: src.value, fallback: '▤' }))
  app.mount(host)
  expect(host.querySelector('img')).toBeNull()
  expect(host.textContent).toBe('▤')
  src.value = 'javascript:alert(1)'
  await nextTick()
  expect(host.querySelector('img')).toBeNull()
  src.value = '/images/a.svg'
  await nextTick()
  expect(host.querySelector('img')?.getAttribute('src')).toBe('/images/a.svg')
  host.querySelector('img')!.dispatchEvent(new Event('error'))
  await nextTick()
  expect(host.querySelector('img')).toBeNull()
  expect(host.textContent).toBe('▤')
  src.value = 'https://example.com/icon.png'
  await nextTick()
  expect(host.querySelector('img')).not.toBeNull()
  expect(host.querySelector('img')?.getAttribute('alt')).toBe('')
})
