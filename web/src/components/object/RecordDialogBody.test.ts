/* eslint-disable vue/one-component-per-file -- Probe lazy section lifecycle without mounting editors. */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive, type App } from 'vue'
import type { Model } from '../../api'
import RecordDialogBody from './RecordDialogBody.vue'
const state = vi.hoisted(() => ({ logs: vi.fn() }))
vi.mock('../../views/extensions', () => ({ resolveExtension: () => undefined }))
vi.mock('./ObjectForm.vue', () => ({ default: { render: () => h('div', { class: 'fields' }) } }))
vi.mock('./ObjectLogs.vue', () => ({
  default: defineComponent({
    props: { active: Boolean },
    setup(props) {
      state.logs()
      return () => h('input', { class: 'logs', 'data-active': props.active })
    },
  }),
}))
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.clearAllMocks()
})
it('defers log fields until activation, preserves the visited draft, and resets on object changes', async () => {
  const props = reactive({
    model: { name: 'master' } as Model,
    current: { table: 'master', id: 1 },
    groups: [],
    logGroups: [],
    readonly: false,
    fieldsReadonly: false,
    loading: false,
    saving: false,
    section: 'fields',
    dirty: false,
  })
  host = document.createElement('div')
  app = createApp(() => h(RecordDialogBody, { ...props, modelValue: {} }))
  app.component(
    'ASpin',
    defineComponent({
      setup:
        (_, { slots }) =>
        () =>
          slots.default?.(),
    }),
  )
  app.mount(host)
  await nextTick()
  expect(state.logs).not.toHaveBeenCalled()
  props.section = 'child'
  await nextTick()
  expect(state.logs).not.toHaveBeenCalled()
  props.section = 'logs'
  await nextTick()
  const input = host.querySelector<HTMLInputElement>('input.logs')!
  input.value = '日志区草稿'
  expect(state.logs).toHaveBeenCalledOnce()
  props.section = 'fields'
  await nextTick()
  expect(host.querySelector('input.logs')).toBe(input)
  expect(input.getAttribute('data-active')).toBe('false')
  props.section = 'logs'
  await nextTick()
  expect(host.querySelector('input.logs')).toBe(input)
  expect(input.value).toBe('日志区草稿')
  props.section = 'fields'
  props.current = { table: 'master', id: 2 }
  await nextTick()
  expect(host.querySelector('input.logs')).toBeNull()
  props.section = 'logs'
  await nextTick()
  expect(state.logs).toHaveBeenCalledTimes(2)
  expect(host.querySelector('input.logs')).not.toBe(input)
})
