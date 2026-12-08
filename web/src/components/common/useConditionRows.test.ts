import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import { expect, it } from 'vitest'
import { hasConditionValue, useConditionRows } from './useConditionRows'

it('treats empty selections and ranges as unfilled', () => {
  expect(hasConditionValue(undefined)).toBe(false)
  expect(hasConditionValue('')).toBe(false)
  expect(hasConditionValue([])).toBe(false)
  expect(hasConditionValue({ ids: [], labels: [], exclude: false })).toBe(false)
  expect(hasConditionValue({ from: '', to: '3' })).toBe(true)
  expect(hasConditionValue('Y')).toBe(true)
  expect(hasConditionValue(0)).toBe(true)
})

it('shows three rows by the rendered column count and opens for hidden values', async () => {
  const keys = Array.from({ length: 14 }, (_, i) => 'f' + i)
  const values = ref<Record<string, unknown>>({})
  let rows!: ReturnType<typeof useConditionRows>
  const app = createApp(
    defineComponent({
      setup() {
        const form = ref<HTMLElement>()
        rows = useConditionRows(
          form,
          () => keys,
          () => values.value,
          4,
        )
        return () =>
          h('form', { ref: form, style: 'display:grid;grid-template-columns:1fr 1fr 1fr' })
      },
    }),
  )
  const host = document.createElement('div')
  document.body.append(host)
  app.mount(host)
  try {
    await nextTick()
    // jsdom computes the inline grid: three columns, so nine conditions show.
    expect(rows.shown(8)).toBe(true)
    expect(rows.shown(9)).toBe(false)
    expect(rows.overflow.value).toBe(true)
    rows.toggle()
    expect(rows.shown(13)).toBe(true)
    rows.toggle()
    expect(rows.shown(13)).toBe(false)
    values.value = { f12: 'x' }
    await nextTick()
    expect(rows.open.value).toBe(true)
    expect(rows.hiddenFilled.value).toBe(true)
  } finally {
    app.unmount()
    host.remove()
  }
})
