import { computed, reactive, ref, watch, type Ref } from 'vue'
import { api } from '../../api'
import { conditionDescription } from '../../components/common/conditionDescription'
import type { Action, Capabilities } from './types'
import type { MoreProps } from './useMoreActions'

interface ExportPreset {
  id: string
  name: string
  columns: string[]
  field_order?: string[]
  format: string
  separator: string
}
interface Sample {
  sort: string
  direction: string
  rows: Record<string, string>[]
  total: number
}
export type ExportState = ReturnType<typeof useMoreExport>
export function useMoreExport(
  props: MoreProps,
  caps: Ref<Capabilities | undefined>,
  action: Ref<Action | undefined>,
  run: (work: () => Promise<void>) => Promise<void>,
) {
  const format = ref('xlsx')
  const filename = ref('')
  const separator = ref(',')
  const order = ref<string[]>([])
  const disabled = ref<string[]>([])
  const presets = ref<ExportPreset[]>([])
  const presetId = ref('')
  const sample = ref<Sample>()
  const sampleError = ref('')
  const presetError = ref('')
  const loadingPresets = ref(false)
  const base = computed(() => `/a/lists/${props.model.name}`)
  const items = computed(() =>
    (caps.value?.schema.fields ?? []).map((field) =>
      props.context?.parent && field.child_export_blocked
        ? { ...field, export: false, export_blocked: field.child_export_blocked }
        : field,
    ),
  )
  const allowed = computed(
    () => new Set(items.value.filter((f) => f.export && f.key !== 'id').map((f) => f.key)),
  )
  const displayed = computed(() => order.value.filter((key) => allowed.value.has(key)))
  const columns = computed(() => displayed.value.filter((key) => !disabled.value.includes(key)))
  const layout = computed(
    () =>
      props.model.layouts.find(
        (l) => l.id === (props.context?.qlcId ?? props.model.default_layout),
      ) ?? props.model.layouts[0],
  )
  const query = computed(() => ({
    ...props.context?.appliedQuery,
    filter: props.context?.exportFilter ?? props.context?.appliedQuery.filter ?? {},
    parent: props.context?.parent,
    scope: 'result',
  }))
  const summary = computed(() => {
    const q = query.value
    const fields = props.model.fields
    const description = Object.entries(q.filter)
      .map(([key, value]) => {
        const field = fields.find((f) => f.key === key)
        return conditionDescription(field?.label ?? key, field, value)
      })
      .filter(Boolean)
      .join(' 并且 ')
    const directions = (q.sort ? q.direction : sample.value?.direction)?.split(',') ?? []
    const sort = (q.sort || sample.value?.sort)
      ?.split(',')
      .map((key, i) => `${key} ${directions[i] || 'asc'}`)
      .join('、')
    return `已应用条件：${description || '无'}；排序：${sort || '列表默认排序'}`
  })
  const canSavePreset = computed(
    () =>
      !!columns.value.length &&
      (format.value !== 'txt' || (!!separator.value.length && !/[\r\n]/.test(separator.value))),
  )
  const canSubmit = computed(() => !!filename.value.trim() && canSavePreset.value)

  function restoreFields() {
    order.value = [...new Set(layout.value?.selections.map((s) => s.key) ?? [])].filter((key) =>
      allowed.value.has(key),
    )
    disabled.value = []
    presetId.value = ''
  }
  function reset() {
    restoreFields()
    format.value = 'xlsx'
    separator.value = ','
    const now = new Date()
    const stamp = [now.getMonth() + 1, now.getDate(), now.getHours(), now.getMinutes()]
      .map((n) => String(n).padStart(2, '0'))
      .join('')
    filename.value = props.model.name.toUpperCase() + stamp
  }
  function toggle(key: string) {
    disabled.value = disabled.value.includes(key)
      ? disabled.value.filter((k) => k !== key)
      : [...disabled.value, key]
  }
  function add(key: string) {
    if (allowed.value.has(key) && !order.value.includes(key)) order.value = [...order.value, key]
  }
  function move(key: string, target: string) {
    const next = [...order.value]
    const from = next.indexOf(key)
    const to = next.indexOf(target)
    if (from < 0 || to < 0 || from === to) return
    next.splice(from, 1)
    next.splice(to, 0, key)
    order.value = next
  }
  function applyPreset(id: string) {
    if (!id) {
      restoreFields()
      format.value = 'xlsx'
      separator.value = ','
      return
    }
    const preset = presets.value.find((p) => p.id === id)
    if (!preset) return
    presetId.value = id
    order.value = (preset.field_order ?? preset.columns).filter((key) => allowed.value.has(key))
    disabled.value = order.value.filter((key) => !preset.columns.includes(key))
    format.value = preset.format
    separator.value = preset.separator
  }
  async function savePreset(name: string) {
    let saved = false
    await run(async () => {
      const preset = await api<ExportPreset>(base.value + '/export-presets', 'POST', {
        name,
        parent: props.context?.parent,
        columns: columns.value,
        field_order: displayed.value,
        format: format.value,
        separator: separator.value,
      })
      presets.value = [...presets.value, preset].sort((a, b) => a.name.localeCompare(b.name))
      presetId.value = preset.id
      saved = true
    })
    return saved
  }
  async function deletePreset() {
    const id = presetId.value
    if (!id) return
    await run(async () => {
      await api(base.value + '/export-presets/' + id, 'DELETE')
      presets.value = presets.value.filter((p) => p.id !== id)
      applyPreset('')
    })
  }
  watch([action, base], async ([current, path], _, cleanup) => {
    if (current !== 'export') return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    presets.value = []
    presetError.value = ''
    loadingPresets.value = true
    try {
      const data = await api<{ presets: ExportPreset[] }>(
        path + '/export-presets',
        'GET',
        undefined,
        { signal: controller.signal },
      )
      if (!controller.signal.aborted) presets.value = data.presets
    } catch (err) {
      if (!controller.signal.aborted) presetError.value = (err as Error).message
    } finally {
      if (!controller.signal.aborted) loadingPresets.value = false
    }
  })
  watch(
    [action, base, caps, () => JSON.stringify(query.value)],
    async ([current, path], _, cleanup) => {
      if (current !== 'export') return
      const controller = new AbortController()
      cleanup(() => controller.abort())
      sample.value = undefined
      sampleError.value = ''
      try {
        const data = await api<Sample>(
          path + '/exports/preview',
          'POST',
          { query: query.value },
          { signal: controller.signal },
        )
        if (!controller.signal.aborted) sample.value = data
      } catch (err) {
        if (!controller.signal.aborted) sampleError.value = (err as Error).message
      }
    },
  )
  return reactive({
    layout,
    format,
    filename,
    separator,
    displayed,
    disabled,
    columns,
    items,
    query,
    summary,
    canSavePreset,
    canSubmit,
    presetId,
    presets,
    sample,
    sampleError,
    presetError,
    loadingPresets,
    reset,
    restoreFields,
    toggle,
    add,
    move,
    applyPreset,
    savePreset,
    deletePreset,
  })
}
