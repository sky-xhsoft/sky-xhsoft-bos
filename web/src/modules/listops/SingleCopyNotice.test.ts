import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import SingleCopyNotice from './SingleCopyNotice.vue'
import type { CopyDetail } from './types'

let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('显示复制说明与明细数量，默认不复制，并支持打开来源', async () => {
  const checked = ref(false)
  let opened = false
  const details: CopyDetail[] = [
    { table: 'child', label: '字段', count: 32, readable: true, creatable: true },
    { table: 'hidden', label: '日志', count: 0, readable: false, creatable: false },
    { table: 'empty', label: '空明细', count: 0, readable: true, creatable: false },
  ]
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(SingleCopyNotice, {
      source: 'SYS_TABLE（#10010）',
      count: 14,
      details,
      modelValue: checked.value,
      'onUpdate:modelValue': (v: boolean) => {
        checked.value = v
      },
      onSource: () => {
        opened = true
      },
    }),
  )
  app.use(ArcoVue).mount(host)
  expect(host.textContent).toContain('带入 14 个字段')
  expect(host.textContent).toContain('字段（32 条）')
  const checkbox = host.querySelector<HTMLInputElement>('input[type=checkbox]')!
  expect(checkbox.checked).toBe(false)
  expect(host.textContent).toContain('没有查看权限，不复制')
  expect(checkbox.disabled).toBe(false)
  checkbox.click()
  await nextTick()
  expect(checked.value).toBe(true)
  host.querySelector<HTMLElement>('.arco-link')!.click()
  expect(opened).toBe(true)
})
it.each([
  { creatable: false, reason: '无权限', copy_blocked: '', message: '无权限' },
  { creatable: true, reason: '', copy_blocked: '没有孙表新增权限', message: '没有孙表新增权限' },
])('存在阻止原因 $message 时禁用明细复制', ({ creatable, reason, copy_blocked, message }) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(SingleCopyNotice, {
      source: '来源',
      count: 1,
      modelValue: false,
      details: [
        {
          table: 'child',
          label: '子表',
          count: 1,
          readable: true,
          creatable,
          reason,
          copy_blocked,
        },
      ],
    }),
  )
  app.use(ArcoVue).mount(host)
  expect(host.textContent).toContain(message)
  expect(host.querySelector<HTMLInputElement>('input[type=checkbox]')!.disabled).toBe(true)
})
