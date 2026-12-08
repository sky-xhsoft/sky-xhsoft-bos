import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import { editable, type Model } from '../api'
import { dataApi } from '../views/dataSources'
import { useObjectEditor } from './useObjectEditor'
vi.mock('../views/dataSources', () => ({ dataApi: vi.fn() }))
let app: App, host: HTMLElement
function setup() {
  const model: Model = {
    id: 2,
    label: '子表',
    default_layout: 1,
    layouts: [],
    name: 'child',
    mask: 'AMDQ',
    tabs: [],
    fields: [
      {
        id: 21,
        type: 'number',
        required: true,
        default: null,
        key: 'parent_id',
        original: 'PARENT_ID',
        label: '父表',
        physical: true,
        mask: '1111111111',
        modifiable: true,
        obtain: 'object',
        reference_name: 'master',
      },
      {
        id: 22,
        type: 'number',
        required: false,
        default: null,
        key: 'other_id',
        original: 'OTHER_ID',
        label: '另一引用',
        physical: true,
        mask: '1111111111',
        modifiable: true,
        obtain: 'object',
        reference_name: 'master',
      },
    ],
  }
  vi.mocked(dataApi).mockImplementation(async (path) => {
    if (path === '/meta/child') return model as never
    if (path === '/meta/master')
      return { tabs: [{ table: 'child', foreign_key: 'parent_id' }] } as never
    const record = { id: 4, parent_id: 3, other_id: 5, _permissions: { M: true, D: true } }
    if (path.includes('screen=1'))
      return {
        model: structuredClone(model),
        record,
        parent_key: path.includes('parent_table') ? 'parent_id' : undefined,
      } as never
    return record as never
  })
  host = document.createElement('div')
  document.body.append(host)
  let state!: ReturnType<typeof useObjectEditor>
  app = createApp({
    setup() {
      state = useObjectEditor()
      return () => h('div')
    },
  })
  app.mount(host)
  return state
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.resetAllMocks()
})
it.each([null, 4])(
  'locks only the configured parent FK in new/existing child object %s',
  async (id) => {
    const state = setup()
    await state.open('child', id, { table: 'master', id: 3 })
    expect(state.form.value.parent_id).toBe(3)
    const fields = state.groups.value.flatMap((g) => g.fields)
    expect(
      editable(
        fields.find((f) => f.key === 'parent_id')!,
        id === null,
      ),
    ).toBe(false)
    expect(
      editable(
        fields.find((f) => f.key === 'other_id')!,
        id === null,
      ),
    ).toBe(true)
    if (id !== null)
      expect(dataApi).toHaveBeenCalledWith(
        '/data/child/4?screen=1&parent_table=master&parent_id=3',
        'GET',
        undefined,
        { signal: expect.any(AbortSignal) },
      )
    // Opening without a relationship removes the UI lock.
    await state.open('child', 4)
    expect(
      editable(
        state.groups.value.flatMap((g) => g.fields).find((f) => f.key === 'parent_id')!,
        false,
      ),
    ).toBe(true)
  },
)

it('aborts a replaced object and a closed object, ignoring their late data', async () => {
  const state = setup()
  let resolve!: (value: unknown) => void
  let signal!: AbortSignal
  const original = vi.mocked(dataApi).getMockImplementation()!
  vi.mocked(dataApi).mockImplementation((path, method, body, options) => {
    if (path === '/data/child/4?screen=1') {
      signal = (options as { signal: AbortSignal }).signal
      return new Promise((done) => {
        resolve = done
      })
    }
    return original(path, method, body, options)
  })
  const old = state.open('child', 4)
  await Promise.resolve()
  const oldSignal = signal
  await state.open('child', null)
  expect(oldSignal.aborted).toBe(true)
  resolve({ id: 4, name: 'late' })
  await old
  expect(state.current.value?.id).toBeNull()
  expect(state.form.value.name).toBeUndefined()
  const pending = state.open('child', 4)
  await Promise.resolve()
  state.back()
  expect(signal.aborted).toBe(true)
  resolve({ id: 4, name: 'closed' })
  await pending
  expect(state.current.value).toBeUndefined()
  expect(state.error.value).toBe('')
})

it('merges a policy refresh into the post-save open, but revalidates when no open follows', async () => {
  const state = setup()
  await state.open('child', 4)
  vi.mocked(dataApi).mockClear()
  state.saving.value = true
  await nextTick()
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  expect(dataApi).not.toHaveBeenCalled()
  state.saving.value = false
  await state.open('child', 4)
  await nextTick()
  expect(vi.mocked(dataApi).mock.calls.map(([path]) => path)).toEqual(['/data/child/4?screen=1'])
  vi.mocked(dataApi).mockClear()
  state.saving.value = true
  await nextTick()
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  state.saving.value = false
  for (let i = 0; i < 4; i++) await nextTick()
  expect(vi.mocked(dataApi).mock.calls.map(([path]) => path)).toEqual([
    '/meta/child',
    '/data/child/4',
  ])
})
