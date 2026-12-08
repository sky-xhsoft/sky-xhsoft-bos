<script setup lang="ts">
// Single reference input as in the original object page: a text box holding the referenced
// record's AK. Typing shows suggestions (object_query.js DynamicQuery: AK and description,
// ↑↓ move and fill the box, back to the typed text past either end, Enter or click accepts,
// “关闭” or leaving the box closes them). Text that was typed but not picked is resolved as
// an exact AK when the box is left or Enter is pressed.
import { useLatestRequest, isCancelled } from '../../composables/useLatestRequest'
import { computed, onUnmounted, ref, watch } from 'vue'
import { api, type Field, type Ref } from '../../api'
import { referenceParams } from '../../modules/catalog/references'
const props = defineProps<{
  field: Field
  /** The current record (id + AK/DK), or undefined when empty. */
  current?: Ref
  disabled?: boolean
  referenceRecord?: Record<string, unknown>
  referenceParentValue?: unknown
}>()
const emit = defineEmits<{ select: [row: Ref | null]; error: [message: string] }>()

const ak = (row?: Ref) => (row ? (row.ak ?? row.label) : '')
const text = ref(ak(props.current))
/** What the user typed (DynamicQuery qdata), restored when ↑↓ pass the list ends. */
const typed = ref('')
const dirty = ref(false)
const suggestions = ref<Ref[]>([])
const open = ref(false)
const active = ref(-1)
const listId = `reference-suggest-${Math.random().toString(36).slice(2)}`
let timer: ReturnType<typeof setTimeout> | undefined
let request = 0
const reads = useLatestRequest()

watch(
  () => props.current,
  (row) => {
    if (!dirty.value) text.value = ak(row)
  },
)
const params = computed(
  () =>
    `${referenceParams(props.field, props.referenceRecord)}${props.referenceParentValue ? `&parent_id=${Number(props.referenceParentValue)}` : ''}`,
)
function input(value: string) {
  reads.cancel()
  request++
  text.value = value
  typed.value = value
  dirty.value = true
  active.value = -1
  clearTimeout(timer)
  if (!value.trim()) {
    open.value = false
    suggestions.value = []
    return
  }
  timer = setTimeout(() => suggest(value), 250)
}
async function suggest(value: string) {
  const current = ++request
  const signal = reads.start()
  try {
    const rows = await api<Ref[]>(
      `/references/${props.field.reference}?q=${encodeURIComponent(value)}&limit=10${params.value}`,
      'GET',
      undefined,
      { signal },
    )
    if (signal.aborted || current !== request || text.value !== value) return
    suggestions.value = rows
    open.value = rows.length > 0
  } catch (e) {
    if (current === request && !isCancelled(e)) emit('error', (e as Error).message)
  }
}
function close() {
  clearTimeout(timer)
  reads.cancel()
  request++
  open.value = false
  active.value = -1
}
function choose(row: Ref) {
  clearTimeout(timer)
  request++
  text.value = ak(row)
  dirty.value = false
  close()
  emit('select', row)
}
/** Typed text not picked from the list: an exact AK, or empty to clear. */
async function commit() {
  clearTimeout(timer)
  close()
  if (!dirty.value) return
  const value = text.value.trim()
  if (!value) {
    dirty.value = false
    emit('select', null)
    return
  }
  if (props.current && value === ak(props.current)) {
    dirty.value = false
    return
  }
  const signal = reads.start()
  try {
    const rows = await api<Ref[]>(
      `/references/${props.field.reference}?limit=2&ak=${encodeURIComponent(value)}${params.value}`,
      'GET',
      undefined,
      { signal },
    )
    if (signal.aborted) return
    if (rows.length !== 1)
      throw new Error(`${props.field.label}“${value}”不存在、不唯一或不在允许范围内`)
    choose(rows[0]!)
  } catch (e) {
    if (!isCancelled(e)) emit('error', (e as Error).message)
  }
}
function keydown(event: KeyboardEvent) {
  if (event.key === 'Enter') {
    event.preventDefault()
    const row = open.value ? suggestions.value[active.value] : undefined
    if (row) choose(row)
    else commit()
    return
  }
  if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    text.value = typed.value
    close()
    return
  }
  if ((event.key !== 'ArrowDown' && event.key !== 'ArrowUp') || !open.value) return
  event.preventDefault()
  const last = suggestions.value.length - 1
  if (event.key === 'ArrowDown') active.value = active.value >= last ? -1 : active.value + 1
  else active.value = active.value === -1 ? last : active.value - 1
  text.value = active.value === -1 ? typed.value : ak(suggestions.value[active.value])
}
function blur() {
  // A suggestion click uses mousedown.prevent, so leaving the box here is a real blur.
  commit()
}
onUnmounted(() => clearTimeout(timer))
defineExpose({ commit })
</script>
<template>
  <div class="reference-input">
    <input
      class="arco-input reference-input-box"
      role="combobox"
      :aria-label="field.label"
      aria-autocomplete="list"
      :aria-expanded="open"
      :aria-controls="listId"
      :aria-activedescendant="open && active >= 0 ? listId + '-' + active : undefined"
      :title="current?.label"
      :value="text"
      :disabled="disabled"
      autocomplete="off"
      @input="input(($event.target as HTMLInputElement).value)"
      @keydown="keydown"
      @blur="blur"
    />
    <div v-if="open" class="reference-suggest">
      <table :id="listId" role="listbox" :aria-label="field.label + '提示'">
        <tbody>
          <tr
            v-for="(row, i) in suggestions"
            :id="listId + '-' + i"
            :key="row.id"
            role="option"
            :aria-selected="i === active"
            :class="{ selected: i === active }"
            @mousedown.prevent="choose(row)"
          >
            <td>{{ ak(row) }}</td>
            <td>{{ row.ak && row.ak !== row.label ? row.label : '' }}</td>
          </tr>
        </tbody>
      </table>
      <div class="reference-suggest-close">
        <a href="#" @mousedown.prevent="close" @click.prevent>关闭</a>
      </div>
    </div>
  </div>
</template>
<style scoped>
.reference-input {
  position: relative;
  flex: 1;
  min-width: 0;
}
.reference-input-box {
  width: 100%;
  height: var(--density-control, 28px);
  padding: 0 8px;
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius, 2px);
  background: var(--color-bg-2);
  color: var(--color-text-1);
  font-size: var(--density-font, 12px);
  font-family: inherit;
}
.reference-input-box:focus {
  outline: none;
  border-color: rgb(var(--primary-6));
}
.reference-input-box:disabled {
  background: var(--color-fill-2);
  color: var(--color-text-4);
}
.reference-suggest {
  position: absolute;
  z-index: 1001;
  top: 100%;
  left: 0;
  width: calc(100% + 20px);
  min-width: 180px;
  background: var(--color-bg-popup, #fff);
  border: 1px solid var(--color-border-2);
  box-shadow: 0 4px 10px rgb(0 0 0 / 10%);
  font-size: 12px;
}
.reference-suggest table {
  width: 100%;
  border-collapse: collapse;
  cursor: default;
}
.reference-suggest td {
  height: 20px;
  padding: 0 6px;
  white-space: nowrap;
}
.reference-suggest tr.selected,
.reference-suggest tr:hover {
  background: var(--color-fill-2);
}
.reference-suggest-close {
  text-align: right;
  padding: 2px 6px;
}
</style>
