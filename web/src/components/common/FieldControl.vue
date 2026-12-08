<script setup lang="ts">
import { useLatestRequest, isCancelled } from '../../composables/useLatestRequest'
import type { ReferenceSelection } from './referenceSelection'
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { api, type Field, type Ref, type Row } from '../../api'
import { referenceParams, referenceText } from '../../modules/catalog/references'
import ReferenceField from './ReferenceField.vue'
import OptionControl from './OptionControl.vue'
import { optionValues, type Choice } from './selectionControl'
import { safeImageURL } from './imageURL'
import ImageField from './ImageField.vue'
import FileField from './FileField.vue'
import FileLink from './FileLink.vue'
import { previewImage } from './imagePreview'
import JsonControl from './JsonControl.vue'
import { structuredTextValue } from './jsonDisplay'
import XmlControl from './XmlControl.vue'
import { dateTimeText, dateTimeWithOffset } from './dateTime'
import ConfiguredControl from './ConfiguredControl.vue'
import { configuredDisplayTypes, formatNumber } from './fieldDisplay'
import { playAlertSound } from './alertSound'
const RichtextControl = defineAsyncComponent(() => import('./RichtextControl.vue'))
const props = defineProps<{
  field: Field
  modelValue: unknown
  disabled?: boolean
  readonly?: boolean
  query?: boolean
  referenceParentValue?: unknown
  referenceRecord?: Record<string, unknown>
  popupContainer?: string
  validationError?: string
  /** Fields of the same form, to name a missing dependency before a lookup. */
  siblings?: Field[]
}>()
const emit = defineEmits<{
  'update:modelValue': [value: unknown]
  jump: [table: string, id: number]
}>()
const referenceRecord = computed(() => ({
  ...props.referenceRecord,
  ...(props.field.reference_parent && props.referenceParentValue !== undefined
    ? { [props.field.reference_parent]: props.referenceParentValue }
    : {}),
}))
const multipleReference = computed(() => !!props.query || !!props.field.multiple)
const multiValue = computed(() =>
  typeof props.modelValue === 'object' ? (props.modelValue as ReferenceSelection | null) : null,
)
const choices = ref<Choice[]>([])
// legend-select: the option legends of the edited table (GET .../legend-choices).
const legendSelection = computed(() => props.field.display_type === 'legend-select')
const configured = computed(() => configuredDisplayTypes.includes(props.field.display_type ?? ''))
// Models from extensions may omit sizes; use the same text fallback as the API.
const textRows = computed(
  () => props.field.display_rows ?? ((props.field.max_length ?? 0) > 256 ? 6 : 1),
)
const textWidth = computed(() =>
  props.query || !props.field.display_width
    ? undefined
    : { width: `${props.field.display_width}ch`, maxWidth: '100%' },
)
// DisplaySetting: textarea / clob edit as multi-line text; image uploads or takes a URL
// (ImageField) and shows a thumbnail; file uploads attachments or takes a URL; the password
// obtain manner (PwdColumnObtain) takes a masked input.
const multiline = computed(() => ['textarea', 'clob'].includes(props.field.display_type ?? ''))
const structuredText = computed(() => structuredTextValue(props.field, props.modelValue))
const editableText = computed(() => structuredText.value ?? props.modelValue)
// Keep the same textarea mounted while its object value is being edited as text.
const editingStructuredText = ref(false)
watch(
  [() => props.field.id, () => props.referenceRecord?.id, structuredText],
  ([field, row, text], [oldField, oldRow]) => {
    if (text !== undefined || field !== oldField || row !== oldRow)
      editingStructuredText.value = text !== undefined
  },
  { immediate: true },
)
const password = computed(() => props.field.obtain === 'password' || !!props.field.password)
const imageSource = computed(() =>
  props.field.display_type === 'image' ? safeImageURL(String(props.modelValue ?? '')) : '',
)
const displayText = computed(() => {
  if (password.value) return props.modelValue ? '******' : '—'
  if (structuredText.value !== undefined) return structuredText.value || '—'
  if (props.field.display_type === 'check') return props.modelValue === 'Y' ? '是' : '否'
  const historical = props.referenceRecord?.[props.field.key + '_label']
  if (historical && props.field.reference) {
    const historicalAK = props.referenceRecord?.[props.field.key + '_ak']
    return referenceText({
      id: Number(props.modelValue),
      label: String(historical),
      ak: historicalAK == null ? undefined : String(historicalAK),
    })
  }
  if (props.field.datetime) return dateTimeText(props.modelValue) || '—'
  // Preserve the existing DATE-only formatting.
  if (props.field.type === 'date' && typeof props.modelValue === 'string' && props.modelValue)
    return props.modelValue.replace('T', ' ').slice(0, 19)
  const formatted =
    props.field.type === 'number' && !props.field.option_group
      ? formatNumber(props.modelValue, props.field.display_props?.format)
      : undefined
  if (formatted !== undefined) return formatted
  return (
    optionValues(props.modelValue)
      .map((v) => choices.value.find((c) => String(c.value) === v)?.label ?? v)
      .join('、') || '—'
  )
})
const loadError = ref('')
let loadVersion = 0
const reads = useLatestRequest()
async function load() {
  const version = ++loadVersion
  const signal = reads.start()
  try {
    loadError.value = ''
    if (props.field.profile_choices) {
      choices.value = props.field.profile_choices
    } else if (legendSelection.value) {
      const id = Number(props.referenceRecord?.id)
      const rows =
        id > 0
          ? await api<Choice[]>(
              `/data/${props.field.source_table}/${id}/legend-choices`,
              'GET',
              undefined,
              { signal },
            )
          : []
      if (!signal.aborted && version === loadVersion) choices.value = rows
    } else if (props.field.reference) {
      // Editable references load in ReferenceField; read-only ones need only the value's label.
      const historical = props.referenceRecord?.[props.field.key + '_label']
      if (!props.readonly || multipleReference.value || historical || !props.modelValue) return
      const rows = await api<Ref[]>(
        `/references/${props.field.reference}?id=${Number(props.modelValue)}&limit=1${referenceParams(props.field, referenceRecord.value)}`,
        'GET',
        undefined,
        { signal },
      )
      if (signal.aborted || version !== loadVersion) return
      choices.value = rows.map((r) => ({ label: referenceText(r), value: r.id }))
    } else if (props.field.option_group) {
      const rows: Row[] = []
      for (let page = 1; ; page++) {
        const data = await api<{ rows: Row[]; total: number }>(
          `/data/sys_limitvalue?filter=${encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: props.field.option_group }))}&page_size=100${page === 1 ? '' : `&page=${page}`}`,
          'GET',
          undefined,
          { signal },
        )
        if (signal.aborted || version !== loadVersion) return
        rows.push(...data.rows)
        if (rows.length >= data.total || !data.rows.length || !data.total) break
      }
      choices.value = rows.map((r) => ({
        label: String(r.description) + (r.isactive === 'N' ? '（已停用）' : ''),
        value: String(r.value),
        disabled: r.isactive === 'N',
      }))
    }
  } catch (e) {
    if (!signal.aborted && version === loadVersion && !isCancelled(e))
      loadError.value = (e as Error).message
  }
}
watch(
  () => [
    props.field,
    props.readonly,
    props.field.reference ? props.modelValue : undefined,
    referenceParams(props.field, referenceRecord.value),
    legendSelection.value ? props.referenceRecord?.id : undefined,
  ],
  () => load(),
  { immediate: true },
)
</script>
<template>
  <div class="control-wrap">
    <ConfiguredControl
      v-if="!query && !password && configured && field.display_type !== 'sound'"
      :field="field"
      :model-value="modelValue"
      :disabled="disabled || readonly"
      :record="referenceRecord"
      :popup-container="popupContainer"
      :validation-error="validationError"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <JsonControl
      v-else-if="!query && !password && field.display_type === 'json'"
      :field="field"
      :model-value="modelValue"
      :readonly="readonly"
      :disabled="disabled"
      :validation-error="validationError"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <component
      :is="field.display_type === 'xml' ? XmlControl : RichtextControl"
      v-else-if="!query && !password && ['xml', 'richtext'].includes(field.display_type ?? '')"
      :field="field"
      :model-value="modelValue"
      :readonly="readonly"
      :disabled="disabled"
      :validation-error="validationError"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <span
      v-else-if="readonly"
      class="field-readonly"
      :class="{ 'json-text-value': structuredText !== undefined }"
      :aria-label="field.label"
    >
      <template v-if="multipleReference && field.reference_name">
        <a
          v-for="(id, i) in multiValue?.ids ?? []"
          :key="id"
          href="#"
          @click.prevent="emit('jump', field.reference_name!, id)"
        >
          {{ multiValue?.labels?.[i] ?? id }} ↗
        </a>
        <span v-if="!multiValue?.ids?.length">—</span>
      </template>
      <a
        v-else-if="field.reference_name && modelValue"
        href="#"
        @click.prevent="emit('jump', field.reference_name, Number(modelValue))"
      >
        {{ displayText }} ↗
      </a>
      <FileLink v-else-if="field.display_type === 'file'" :value="modelValue" />
      <button
        v-else-if="imageSource"
        type="button"
        class="image-thumb"
        :aria-label="'查看大图 ' + field.label"
        @click="previewImage(imageSource, field.label)"
      >
        <img class="field-image" :src="imageSource" :alt="field.label" />
      </button>
      <template v-else>{{ displayText }}</template>
    </span>
    <ReferenceField
      v-else-if="field.reference"
      :field="field"
      :model-value="modelValue"
      :disabled="disabled"
      :query="query"
      :reference-parent-value="referenceParentValue"
      :reference-record="referenceRecord"
      :popup-container="popupContainer"
      :siblings="siblings"
      @update:model-value="emit('update:modelValue', $event)"
      @jump="(table: string, id: number) => emit('jump', table, id)"
    />
    <OptionControl
      v-else-if="
        field.profile_choices ||
        field.option_group ||
        field.display_type === 'check' ||
        legendSelection
      "
      :field="field"
      :choices="choices"
      :model-value="modelValue"
      :query="query"
      :disabled="disabled"
      :popup-container="popupContainer"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <ImageField
      v-else-if="!query && field.display_type === 'image'"
      :field="field"
      :model-value="modelValue"
      :disabled="disabled"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <FileField
      v-else-if="!query && field.display_type === 'file'"
      :field="field"
      :model-value="modelValue"
      :disabled="disabled"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-input-number
      v-else-if="field.type === 'number'"
      :aria-label="field.label"
      :model-value="modelValue as number | undefined"
      :disabled="disabled"
      :placeholder="query ? '不限' : '请输入'"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-date-picker
      v-else-if="field.type === 'date'"
      :aria-label="field.label"
      :model-value="
        field.datetime && modelValue ? dateTimeText(modelValue) : (modelValue as string | undefined)
      "
      :show-time="!!field.datetime"
      :format="field.datetime ? 'YYYY-MM-DD HH:mm:ss' : 'YYYY-MM-DD'"
      :value-format="field.datetime ? 'YYYY-MM-DD HH:mm:ss' : 'YYYY-MM-DD'"
      :disabled="disabled"
      style="width: 100%"
      @update:model-value="
        emit('update:modelValue', field.datetime ? dateTimeWithOffset($event) : $event)
      "
    />
    <a-input-password
      v-else-if="!query && password"
      :style="textWidth"
      :input-attrs="{ 'aria-label': field.label, autocomplete: 'new-password' }"
      :model-value="modelValue as string | undefined"
      :disabled="disabled"
      :max-length="field.max_length"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-textarea
      v-else-if="!query && (textRows > 1 || multiline || editingStructuredText)"
      :textarea-attrs="{
        'aria-label': field.label,
        rows: textRows,
        cols: field.display_width,
      }"
      :model-value="editableText as string | undefined"
      :disabled="disabled"
      :style="textWidth"
      :max-length="field.max_length"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <a-input
      v-else
      :class="{ 'field-uppercase': field.uppercase }"
      :style="textWidth"
      :input-attrs="{ 'aria-label': field.label }"
      :model-value="editableText as string | undefined"
      :disabled="disabled"
      :max-length="field.max_length"
      :placeholder="query ? '输入关键词' : '请输入'"
      allow-clear
      @update:model-value="emit('update:modelValue', $event)"
    />
    <!-- sound: the chosen tone can be played before saving. -->
    <a-button
      v-if="!query && field.display_type === 'sound'"
      size="small"
      :aria-label="'试听' + field.label"
      @click="playAlertSound(String(modelValue ?? ''))"
    >
      试听
    </a-button>
    <small v-if="loadError" class="field-error">{{ loadError }}</small>
  </div>
</template>
<style scoped>
.json-text-value {
  display: block;
  font-family: monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
