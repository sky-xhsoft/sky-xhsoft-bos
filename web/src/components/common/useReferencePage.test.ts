import { afterEach, expect, it, vi } from 'vitest'
import { effectScope, nextTick, reactive } from 'vue'
import { api, type Field } from '../../api'
import { useReferencePage } from './useReferencePage'
vi.mock('../../api', () => ({ api: vi.fn() }))
afterEach(() => vi.mocked(api).mockReset())

it('cancels lookup pages on replacement, close and disposal without accepting stale rows', async () => {
  const requests: { signal: AbortSignal; resolve: (data: unknown) => void }[] = []
  vi.mocked(api).mockImplementation(
    (_path, _method, _body, options) =>
      new Promise((resolve) => {
        requests.push({ signal: (options as { signal: AbortSignal }).signal, resolve })
      }),
  )
  const scope = effectScope()
  const props = reactive({ visible: true, field: { reference: 1 } as Field })
  const page = scope.run(() => useReferencePage(props, vi.fn()))!
  page.turnPage(2)
  expect(requests[0]!.signal.aborted).toBe(true)
  props.visible = false
  await nextTick()
  expect(requests[1]!.signal.aborted).toBe(true)
  for (const request of requests) request.resolve([{ id: 99, label: 'late' }])
  await nextTick()
  await nextTick()
  expect(page.rows.value).toEqual([])
  expect(page.error.value).toBe('')
  props.visible = true
  await nextTick()
  scope.stop()
  expect(requests[2]!.signal.aborted).toBe(true)
  requests[2]!.resolve([])
})
