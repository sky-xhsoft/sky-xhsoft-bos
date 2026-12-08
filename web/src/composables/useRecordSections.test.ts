import { expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
vi.mock('../api', () => ({ api: vi.fn() }))
import type { useObjectEditor } from './useObjectEditor'
import { useRecordAccess } from './useRecordSections'

it('locks a status-locked form while awaiting approval and unlocks after cancellation', () => {
  const form = ref<{ status: number; _state_locks: Record<string, string> }>({
    status: 1,
    _state_locks: {},
  })
  const editor = {
    form,
    viewOnly: ref(false),
    current: ref({ table: 'test_document', id: 1 }),
    model: ref({ mask: 'AMDQSUV' }),
  } as unknown as ReturnType<typeof useObjectEditor>
  const { objectReadonly, fieldsReadonly, toolbarModel } = useRecordAccess(editor, ref(false))
  expect(fieldsReadonly.value).toBe(false)
  for (const status of [3, 2]) {
    form.value = {
      status,
      _state_locks: { M: '审批中的单据不能修改', D: '待审或已提交的单据不能删除' },
    }
    expect(objectReadonly.value).toBe(true)
    expect(fieldsReadonly.value).toBe(true)
    expect(toolbarModel.value?.mask).not.toMatch(/[MD]/)
    expect(toolbarModel.value?.mask).toContain('U')
  }
  form.value = { status: 1, _state_locks: {} }
  expect(objectReadonly.value).toBe(false)
  expect(toolbarModel.value?.mask).toContain('M')
})

it('formats audit timestamps to seconds and uses the returned user names', () => {
  const form = ref<Record<string, unknown>>({
    ownerid: 1,
    ownerid_label: '创建人员',
    modifierid: 2,
    modifierid_label: '修改人员',
    creationdate: '2026-11-14T03:07:01.55914-06:00',
    modifieddate: '2026-11-15T13:14:15Z',
  })
  const editor = {
    form,
    viewOnly: ref(false),
    current: ref(),
    model: ref(),
  } as unknown as ReturnType<typeof useObjectEditor>
  const { auditText } = useRecordAccess(editor, ref(false))
  expect(auditText.value).toBe(
    '创建：创建人员 2026-11-14 17:07:01 · 修改：修改人员 2026-11-15 21:14:15',
  )
  form.value = {}
  expect(auditText.value).toBe('创建：— — · 修改：— —')
})

it('protects section changes and refreshes unfiltered counts without stale record replies', async () => {
  const { api } = await import('../api')
  const { useRecordSections } = await import('./useRecordSections')
  const current = ref({ table: 'master', id: 1 })
  const loading = ref(true)
  const tabs = ref([
    { table: 'child', label: '子表', foreign_key: 'master_id', inline: 'Y', display_mode: 'I' },
  ])
  const error = ref('')
  let dirty = true
  const state = effectScope()
  const sections = state.run(() =>
    useRecordSections(
      {
        current,
        loading,
        saving: ref(false),
        error,
        model: ref({ tabs: tabs.value }),
        fieldErrors: ref({}),
      } as unknown as ReturnType<typeof useObjectEditor>,
      () => dirty,
      tabs,
    ),
  )!
  let old!: (value: { counts: { child: number } }) => void
  vi.mocked(api).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        old = resolve
      }),
  )
  loading.value = false
  await nextTick()
  sections.changeSection('logs')
  expect(sections.objectSection.value).toBe('fields')
  expect(error.value).toBe('请先保存或取消子表修改')
  dirty = false
  sections.changeSection('logs')
  expect(sections.objectSection.value).toBe('logs')
  vi.mocked(api).mockResolvedValueOnce({ counts: { child: 4 } })
  await sections.refreshChildCount('child')
  expect(sections.childCounts.value.child).toBe(4)
  old({ counts: { child: 1 } })
  await nextTick()
  expect(sections.childCounts.value.child).toBe(4)
  vi.mocked(api).mockResolvedValueOnce({ counts: { child: 9 } })
  current.value = { table: 'master', id: 2 }
  await nextTick()
  await nextTick()
  expect(sections.objectSection.value).toBe('fields')
  expect(sections.childCounts.value.child).toBe(9)
  expect(vi.mocked(api).mock.calls.at(-1)?.[0]).toBe('/data/master/2/counts')
  state.stop()
})

it('preserves the selected child during policy/filtered-tab refresh, including a dirty child', async () => {
  const { api } = await import('../api')
  const { useRecordSections } = await import('./useRecordSections')
  vi.mocked(api).mockResolvedValue({ counts: { child: 1 } })
  const tabs = ref([{ table: 'child', label: '子表', foreign_key: 'master_id' }])
  let dirty = false
  const state = effectScope()
  const sections = state.run(() =>
    useRecordSections(
      {
        current: ref({ table: 'master', id: 1 }),
        loading: ref(false),
        saving: ref(false),
        error: ref(''),
        model: ref({ tabs: tabs.value }),
        fieldErrors: ref({}),
      } as unknown as ReturnType<typeof useObjectEditor>,
      () => dirty,
      tabs,
    ),
  )!
  sections.changeSection('child')
  dirty = true
  tabs.value = [...tabs.value, { table: 'filtered', label: '条件子表', foreign_key: 'master_id' }]
  await nextTick()
  expect(sections.objectSection.value).toBe('child')
  // Refreshing the same metadata after a child save must also retain that section.
  dirty = false
  tabs.value = tabs.value.map((tab) => ({ ...tab }))
  await nextTick()
  expect(sections.objectSection.value).toBe('child')
  tabs.value = []
  await nextTick()
  expect(sections.objectSection.value).toBe('fields')
  state.stop()
})

it('reuses an unfiltered loaded total, cancels the old count and queries when no total is supplied', async () => {
  const { api } = await import('../api')
  const { useRecordSections } = await import('./useRecordSections')
  const scope = effectScope()
  const sections = scope.run(() =>
    useRecordSections(
      {
        current: ref({ table: 'master', id: 1 }),
        loading: ref(false),
        saving: ref(false),
        error: ref(''),
        fieldErrors: ref({}),
        model: ref({ tabs: [{ table: 'child' }] }),
      } as unknown as ReturnType<typeof useObjectEditor>,
      () => false,
    ),
  )!
  let resolve!: (value: unknown) => void
  vi.mocked(api)
    .mockReset()
    .mockImplementationOnce(
      () =>
        new Promise((done) => {
          resolve = done
        }),
    )
  const old = sections.refreshChildCount('child')
  const signal = (vi.mocked(api).mock.calls[0]![3] as { signal: AbortSignal }).signal
  await sections.refreshChildCount('child', 12)
  expect(signal.aborted).toBe(true)
  resolve({ counts: { child: 2 } })
  await old
  expect(sections.childCounts.value.child).toBe(12)
  expect(api).toHaveBeenCalledTimes(1)
  vi.mocked(api).mockResolvedValueOnce({ counts: { child: 13 } })
  await sections.refreshChildCount('child')
  expect(api).toHaveBeenCalledTimes(2)
  expect(sections.childCounts.value.child).toBe(13)
  scope.stop()
})
