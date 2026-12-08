import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { Model } from '../../api'
import ObjectToolbar from './ObjectToolbar.vue'

let app: App, host: HTMLElement
const button = (name: string) =>
  [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (el) => el.textContent?.trim() === name,
  )
afterEach(() => {
  app?.unmount()
  host?.remove()
})
async function mount(overrides = {}) {
  const props = reactive({
    current: { table: 'master', id: 1 as number | null },
    model: { mask: 'AMDQ' } as Model,
    saving: false,
    loading: false,
    readonly: false,
    copyEnabled: true,
    copyDisabled: false,
    returning: false,
    footerClose: false,
    ...overrides,
  })
  const events = Object.fromEntries(
    ['Save', 'Edit', 'Copy', 'Remove', 'Refresh', 'Close'].map((key) => ['on' + key, vi.fn()]),
  )
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(
      ObjectToolbar,
      { ...props, ...events },
      {
        default: () => h('span', { class: 'extra' }, '扩展'),
        navigation: () => h('span', { class: 'navigation' }, '导航'),
      },
    ),
  ).use(ArcoVue)
  app.mount(host)
  await nextTick()
  return { props, events }
}
it.each([
  ['A', null, false, ['保存', '刷新', '关闭']],
  ['A', 1, false, ['复制', '刷新', '关闭']],
  ['M', 1, false, ['保存', '刷新', '关闭']],
  ['D', 1, false, ['删除', '刷新', '关闭']],
  ['Q', 1, false, ['刷新', '关闭']],
  ['AMDQ', 1, true, ['进入编辑', '刷新', '关闭']],
  ['AQ', 1, true, ['刷新', '关闭']],
] as const)(
  'shows each action only for mask=%s id=%s readonly=%s',
  async (mask, id, readonly, labels) => {
    await mount({ model: { mask }, current: { table: 'master', id }, readonly })
    expect([...host.querySelectorAll('button')].map((el) => el.textContent?.trim())).toEqual(labels)
  },
)
it('forwards actions and preserves extension/navigation order while busy gates update', async () => {
  const { props, events } = await mount({ returning: true })
  for (const [label, event] of [
    ['保存', 'Save'],
    ['删除', 'Remove'],
    ['复制', 'Copy'],
    ['刷新', 'Refresh'],
    ['关闭', 'Close'],
    ['← 返回', 'Close'],
  ]) {
    button(label!)!.click()
    expect(events['on' + event]).toHaveBeenCalled()
  }
  expect(events.onClose).toHaveBeenCalledTimes(2)
  for (const name of ['Save', 'Remove', 'Copy', 'Refresh'])
    expect(events['on' + name]).toHaveBeenCalledOnce()
  const contents = host.querySelector('.object-toolbar')!.textContent!
  expect(contents.indexOf('扩展')).toBeLessThan(contents.indexOf('关闭'))
  expect(contents.indexOf('关闭')).toBeLessThan(contents.indexOf('导航'))
  props.loading = true
  await nextTick()
  for (const name of ['保存', '删除', '复制', '刷新']) expect(button(name)!.disabled).toBe(true)
  expect(button('关闭')!.disabled).toBe(false)
  props.saving = true
  await nextTick()
  expect(button('关闭')!.disabled).toBe(true)
  expect(button('← 返回')!.disabled).toBe(true)
  props.loading = props.saving = false
  props.copyDisabled = true
  await nextTick()
  expect(button('复制')!.disabled).toBe(true)
  props.copyEnabled = false
  props.footerClose = true
  props.readonly = true
  await nextTick()
  expect(button('复制')).toBeUndefined()
  expect(button('关闭')).toBeUndefined()
  button('进入编辑')!.click()
  expect(events.onEdit).toHaveBeenCalledOnce()
  props.model.mask = 'Q'
  await nextTick()
  expect(button('进入编辑')).toBeUndefined()
})
