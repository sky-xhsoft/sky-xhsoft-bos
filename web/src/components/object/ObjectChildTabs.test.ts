/* eslint-disable vue/one-component-per-file -- Mount a host with a lightweight child-table stub. */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import { Alert } from '@arco-design/web-vue'
import ObjectChildTabs from './ObjectChildTabs.vue'
import { Message } from '../common/messages'
vi.mock('../common/messages', () => ({ Message: { warning: vi.fn() } }))
const state = vi.hoisted(() => ({ dirty: false }))
vi.mock('../list/DataTable.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    __esModule: true,
    default: defineComponent({
      props: {
        table: { type: String, required: true },
        parent: { type: Object, required: true },
        readonly: Boolean,
        compact: Boolean,
      },
      setup(props, { expose }) {
        expose({ hasDirty: () => state.dirty })
        return () =>
          h(
            'div',
            {
              'data-child': props.table,
              'data-parent': props.parent.id,
              'data-readonly': props.readonly,
              'data-compact': props.compact,
            },
            props.table,
          )
      },
    }),
  }
})
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  state.dirty = false
})
it('shows unsaved hint, selects the first inline tab, forwards readonly/parent, and guards switching', async () => {
  const selected = ref('fields')
  const parent = ref<{ table: string; id: number }>()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    setup: () => () =>
      h(ObjectChildTabs, {
        modelValue: selected.value,
        'onUpdate:modelValue': (v) => {
          selected.value = v
        },
        tabs: ['first', 'second'].map((table) => ({
          table,
          label: table,
          foreign_key: 'master_id',
          display_mode: 'I',
          inline: 'Y',
        })),
        parent: parent.value,
        counts: { first: 3, second: 5 },
        readonly: true,
      }),
  })
  app.component('AAlert', Alert)
  app.mount(host)
  await nextTick()
  expect(host.textContent).toContain('请先保存对象')
  expect(host.querySelector('[data-child]')).toBeNull()
  expect(selected.value).toBe('first')
  parent.value = { table: 'master', id: 12 }
  await vi.waitFor(() => expect(host.querySelector('[data-child="first"]')).not.toBeNull())
  expect(host.querySelector('[data-child]')?.getAttribute('data-parent')).toBe('12')
  expect(host.querySelector('[data-child]')?.getAttribute('data-readonly')).toBe('true')
  expect(host.textContent).toContain('first (3)')
  state.dirty = true
  const nav = host.querySelector<HTMLElement>('.child-sections')!
  nav.getBoundingClientRect = () => ({ left: 0, right: 200 }) as DOMRect
  host.querySelector<HTMLElement>('[aria-selected="true"]')!.getBoundingClientRect = () =>
    ({ left: 450, right: 550 }) as DOMRect
  const second = () =>
    [...host.querySelectorAll<HTMLElement>('.arco-tabs-tab')].find((el) =>
      el.textContent?.includes('second'),
    )!
  second().click()
  await nextTick()
  expect(selected.value).toBe('first')
  expect(nav.scrollLeft).toBe(350)
  expect(Message.warning).toHaveBeenCalledWith('请先保存或取消子表修改')
  state.dirty = false
  host
    .querySelector('[role=tab]')!
    .dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }))
  await nextTick()
  expect(selected.value).toBe('second')
})

it.each([false, true])(
  '内嵌/独立=%s：全部列表编辑模式均使用明细工具栏并转发只读',
  async (standalone) => {
    const selected = ref('Y')
    const modes = ['Y', 'N', 'NP', 'NS', 'B', '']
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(() =>
      h(ObjectChildTabs, {
        modelValue: selected.value,
        'onUpdate:modelValue': (v) => {
          selected.value = v
        },
        activeSection: standalone ? selected.value : undefined,
        tabs: modes.map((mode) => ({
          table: mode || 'EMPTY',
          inline: mode,
          label: mode || 'EMPTY',
          foreign_key: 'master_id',
          assoc: 'n',
          display_mode: standalone ? 'T' : 'I',
        })),
        parent: { table: 'master', id: 12 },
        readonly: true,
      }),
    )
    app.component('AAlert', Alert)
    app.mount(host)
    for (const mode of modes) {
      selected.value = mode || 'EMPTY'
      await vi.waitFor(() =>
        expect(host.querySelector('[data-child]')?.getAttribute('data-child')).toBe(selected.value),
      )
      expect(host.querySelector('[data-child]')?.getAttribute('data-compact')).toBe('true')
      expect(host.querySelector('[data-child]')?.getAttribute('data-readonly')).toBe('true')
    }
  },
)

it('does not mount an unvisited standalone child; retains the activated panel across fields/logs', async () => {
  const selected = ref('')
  const section = ref('fields')
  const visible = ref(true)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ObjectChildTabs, {
      modelValue: selected.value,
      'onUpdate:modelValue': (v) => (selected.value = v),
      activeSection: section.value,
      tabs: (visible.value ? ['first', 'second'] : []).map((table) => ({
        table,
        label: table,
        foreign_key: 'master_id',
        display_mode: 'T',
      })),
      parent: { table: 'master', id: 12 },
    }),
  )
  app.component('AAlert', Alert)
  app.mount(host)
  await nextTick()
  expect(selected.value).toBe('')
  expect(host.querySelector('[data-child]')).toBeNull()
  section.value = 'logs'
  await nextTick()
  expect(host.querySelector('[data-child]')).toBeNull()
  section.value = 'second'
  await vi.waitFor(() => expect(host.querySelector('[data-child="second"]')).not.toBeNull())
  const panel = host.querySelector('[data-child]')
  state.dirty = true
  section.value = 'fields'
  await nextTick()
  expect(host.querySelector('[data-child]')).toBe(panel)
  expect(selected.value).toBe('second')
  section.value = 'first'
  await nextTick()
  expect(selected.value).toBe('second')
  expect(Message.warning).toHaveBeenCalledWith('请先保存或取消子表修改')
  state.dirty = false
  section.value = 'logs'
  await nextTick()
  section.value = 'second'
  await nextTick()
  expect(host.querySelector('[data-child]')).toBe(panel)
  section.value = 'fields'
  visible.value = false
  await nextTick()
  expect(host.querySelector('[data-child]')).toBeNull()
  visible.value = true
  await nextTick()
  expect(host.querySelector('[data-child]')).toBeNull()
  section.value = 'second'
  await vi.waitFor(() => expect(host.querySelector('[data-child="second"]')).not.toBeNull())
  expect(host.querySelector('[data-child]')).not.toBe(panel)
})
