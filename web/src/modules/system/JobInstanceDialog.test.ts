import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, ref, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import JobInstanceDialog from './JobInstanceDialog.vue'

let app: App | undefined
let host: HTMLDivElement | undefined

afterEach(() => {
  app?.unmount()
  host?.remove()
})

it('任务队列下拉挂载到打开的实例弹窗', async () => {
  host = document.createElement('div')
  document.body.append(host)
  const firstVisible = ref(true)
  const secondVisible = ref(false)
  const props = { busy: false, error: '', recordNo: '', values: {}, parameters: [] }
  app = createApp({
    render: () => [
      h(JobInstanceDialog, { ...props, formId: 'first', visible: firstVisible.value, queues: [] }),
      h(JobInstanceDialog, {
        ...props,
        formId: 'second',
        visible: secondVisible.value,
        queues: [{ id: 9, label: '第二个弹窗的队列' }],
      }),
    ],
  }).use(Arco)
  app.mount(host)
  await vi.waitFor(() =>
    expect(document.querySelector('.c-instance-modal form#first')).not.toBeNull(),
  )
  firstVisible.value = false
  secondVisible.value = true
  await vi.waitFor(() =>
    expect(document.querySelector('.c-instance-modal form#second')).not.toBeNull(),
  )
  expect(document.querySelector('.c-instance-modal form#first')).not.toBeNull()
  const modal = document.querySelector('form#second')!.closest('.c-instance-modal')!
  modal.querySelector<HTMLElement>('[aria-label="实例任务队列"]')!.click()
  await vi.waitFor(() =>
    expect(modal.querySelector('.arco-select-option')?.textContent).toContain('第二个弹窗的队列'),
  )
})
