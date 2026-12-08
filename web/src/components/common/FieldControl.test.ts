import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import { api, type Field } from '../../api'
import FieldControl from './FieldControl.vue'
import { DatePicker } from '@arco-design/web-vue'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('./ReferencePicker.vue', () => ({ default: { render: () => null } }))

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.mocked(api).mockReset()
})

it('keeps the historical label in VIEW and requests scoped suggestions while typing', async () => {
  vi.useFakeTimers()
  vi.mocked(api).mockResolvedValue([
    { id: 7, label: '当前标签', ak: 'P7' },
    { id: 8, label: '可选父对象', ak: 'P8' },
  ])
  const disabled = ref(true)
  const field = {
    id: 1,
    key: 'parent_id',
    reference: 10010,
    source_table: 'sys_column',
    label: '父对象',
  } as Field
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field,
      modelValue: 7,
      disabled: disabled.value,
      referenceRecord: { parent_id: 7, parent_id_label: '历史标签' },
    }),
  )
  for (const tag of ['a-button', 'a-input', 'a-input-number', 'a-date-picker', 'a-textarea'])
    app.component(tag, () => null)
  app.mount(host)
  await nextTick()
  const root = host
  const box = () => root.querySelector<HTMLInputElement>('input[role="combobox"]')!
  expect(box().value).toBe('历史标签')
  expect(api).not.toHaveBeenCalled()
  disabled.value = false
  await nextTick()
  await nextTick()
  // P3 / R6: entering edit keeps the row label; suggestions load only while typing.
  expect(api).not.toHaveBeenCalled()
  box().value = 'P'
  box().dispatchEvent(new Event('input'))
  await vi.advanceTimersByTimeAsync(300)
  await nextTick()
  expect(api).toHaveBeenCalledTimes(1)
  const path = vi.mocked(api).mock.calls[0]?.[0] as string
  expect(path).toContain('q=P&limit=10')
  expect(path).toContain('source_table=sys_column&source_field=parent_id')
  expect(host.querySelector('[role="listbox"]')?.textContent).toContain('P8')
  // ↓ fills the box with the highlighted AK; Enter picks it.
  box().dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }))
  box().dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }))
  await nextTick()
  expect(box().value).toBe('P8')
  vi.useRealTimers()
})

it('uses a time picker with seconds for DATETIME and preserves the date-only picker', async () => {
  const field = ref({ key: 'remind_at', label: '提醒时间', type: 'date', datetime: true } as Field)
  const value = ref<unknown>('2026-11-15T08:25:36-06:00')
  const readonly = ref(false)
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: field.value,
      modelValue: value.value,
      readonly: readonly.value,
      'onUpdate:modelValue': (v) => {
        value.value = v
      },
    }),
  )
  for (const name of ['a-input', 'a-input-number', 'a-input-password', 'a-textarea'])
    app.component(name, () => null)
  app.component('ADatePicker', DatePicker)
  app.mount(host)
  await nextTick()
  const input = host.querySelector('input')!
  expect(input.value).toBe('2026-11-15 22:25:36')
  input.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await nextTick()
  expect(document.querySelector('.arco-panel-date-timepicker')).not.toBeNull()
  input.value = '2026-12-16 15:26:37'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await nextTick()
  expect(value.value).toBe('2026-12-16T15:26:37+08:00')
  expect(input.value).toBe('2026-12-16 15:26:37')
  readonly.value = true
  await nextTick()
  expect(host.textContent).toContain('2026-12-16 15:26:37')
  value.value = null
  await nextTick()
  expect(host.textContent).toContain('—')
  readonly.value = false
  field.value = { ...field.value, datetime: false }
  value.value = '2026-11-15'
  await nextTick()
  expect(host.querySelector('input')!.value).toBe('2026-11-15')
  const dateInput = host.querySelector('input')!
  dateInput.value = '2026-12-16'
  dateInput.dispatchEvent(new Event('input', { bubbles: true }))
  dateInput.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await nextTick()
  expect(value.value).toBe('2026-12-16')
})

it('loads table-specific draft legend choices and shows labels in read-only forms', async () => {
  vi.mocked(api).mockResolvedValue([{ value: 'priority', label: '优先级（priority）' }])
  const record = ref({ id: 181800 })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(FieldControl, {
      field: {
        id: 187800,
        source_table: 'sys_table',
        key: 'show_legends',
        label: '显示图例',
        display_type: 'legend-select',
        multiple: true,
      } as Field,
      modelValue: 'priority',
      readonly: true,
      referenceRecord: record.value,
    }),
  )
  app.mount(host)
  await nextTick()
  await nextTick()
  expect(api).toHaveBeenCalledWith('/data/sys_table/181800/legend-choices', 'GET', undefined, {
    signal: expect.any(AbortSignal),
  })
  expect(host.textContent).toContain('优先级（priority）')
  record.value = { id: 10010 }
  await nextTick()
  await nextTick()
  expect(api).toHaveBeenCalledWith('/data/sys_table/10010/legend-choices', 'GET', undefined, {
    signal: expect.any(AbortSignal),
  })
})

it('loads options once on mount, skips value/disabled changes and aborts when the field changes or closes', async () => {
  const field = ref({ id: 1, key: 'choice', option_group: 10 } as Field)
  const value = ref('a')
  const disabled = ref(false)
  const pending: { signal: AbortSignal; resolve: (value: unknown) => void }[] = []
  vi.mocked(api).mockImplementation(
    (_path, _method, _body, options) =>
      new Promise((resolve) => {
        pending.push({ signal: (options as { signal: AbortSignal }).signal, resolve })
      }),
  )
  host = document.createElement('div')
  app = createApp(() =>
    h(FieldControl, {
      field: field.value,
      modelValue: value.value,
      disabled: disabled.value,
      readonly: true,
    }),
  )
  for (const tag of [
    'a-input-number',
    'a-date-picker',
    'a-input-password',
    'a-textarea',
    'a-input',
    'a-select',
  ])
    app.component(tag, () => null)
  app.mount(host)
  await nextTick()
  value.value = 'b'
  disabled.value = true
  await nextTick()
  expect(api).toHaveBeenCalledTimes(1)
  field.value = { ...field.value, id: 2, option_group: 11 }
  await nextTick()
  expect(pending[0]!.signal.aborted).toBe(true)
  expect(api).toHaveBeenCalledTimes(2)
  app.unmount()
  app = undefined
  expect(pending[1]!.signal.aborted).toBe(true)
  for (const item of pending) item.resolve({ rows: [], total: 0 })
})
