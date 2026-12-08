<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import { useTagFit } from './useTagFit'
import type { Field } from '../../api'
import {
  matchingChoices,
  optionValues,
  orderedValues,
  selectionKind,
  type Choice,
} from './selectionControl'
const props = defineProps<{
  field: Field
  choices: Choice[]
  modelValue: unknown
  query?: boolean
  disabled?: boolean
  popupContainer?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown] }>()
const kind = computed(() => selectionKind(props.field, props.choices.length, props.query))
const search = ref('')
const popup = ref(false)
const draft = ref<string[]>([])
const radioGroup = ref<{ $el: HTMLElement }>()
watch(
  [() => props.modelValue, () => props.choices],
  async () => {
    await nextTick()
    const inputs = [
      ...(radioGroup.value?.$el.querySelectorAll<HTMLInputElement>('input:not(:disabled)') ?? []),
    ]
    const selected = inputs.find((input) => input.value === String(props.modelValue)) ?? inputs[0]
    inputs.forEach((input) => {
      input.tabIndex = input === selected ? 0 : -1
    })
  },
  { immediate: true },
)
function radioKeydown(event: KeyboardEvent) {
  if (props.disabled || !['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key))
    return
  event.preventDefault()
  const inputs = [
    ...(radioGroup.value?.$el.querySelectorAll<HTMLInputElement>('input:not(:disabled)') ?? []),
  ]
  if (!inputs.length) return
  const index = inputs.indexOf(event.target as HTMLInputElement)
  const delta = ['ArrowUp', 'ArrowLeft'].includes(event.key) ? -1 : 1
  const input = inputs[(index + delta + inputs.length) % inputs.length]!
  change(input.value)
  input.focus()
}
const selected = computed(() => optionValues(props.modelValue))
const tagHost = ref<HTMLElement>()
const tagLabels = computed(() =>
  selected.value.map((v) => props.choices.find((c) => String(c.value) === v)?.label ?? v),
)
const tagCount = useTagFit(tagHost, tagLabels)
const multiple = computed(() =>
  ['checkbox-group', 'multiselect', 'popup-options'].includes(kind.value),
)
const available = computed(() => matchingChoices(props.choices, search.value))
const all = computed(
  () =>
    available.value.length > 0 &&
    available.value.every((c) => selected.value.includes(String(c.value))),
)
const partial = computed(
  () => !all.value && available.value.some((c) => selected.value.includes(String(c.value))),
)
const labels = computed(() =>
  selected.value
    .map((v) => props.choices.find((c) => String(c.value) === v)?.label ?? v)
    .join('、'),
)
function change(value: unknown) {
  if (!multiple.value) return emit('update:modelValue', value === '' ? null : (value ?? null))
  const values = orderedValues(optionValues(value), props.choices)
  emit('update:modelValue', props.query ? values : values.join(','))
}
function toggleAll() {
  const values = new Set(selected.value)
  for (const c of available.value) {
    if (all.value) values.delete(String(c.value))
    else values.add(String(c.value))
  }
  change([...values])
}
function keydown(event: KeyboardEvent) {
  if (multiple.value && event.key === 'Backspace' && !search.value && selected.value.length) {
    event.preventDefault()
    event.stopPropagation()
    change(selected.value.slice(0, -1))
  }
}
function openPopup() {
  if (props.disabled) return
  draft.value = [...selected.value]
  search.value = ''
  popup.value = true
}
</script>
<template>
  <a-checkbox
    v-if="kind === 'check'"
    :aria-label="field.label"
    :model-value="modelValue === 'Y'"
    :disabled="disabled"
    @update:model-value="emit('update:modelValue', $event ? 'Y' : 'N')"
  >
    是
  </a-checkbox>
  <a-radio-group
    v-else-if="kind === 'radio'"
    ref="radioGroup"
    :aria-label="field.label"
    :model-value="modelValue == null ? undefined : String(modelValue)"
    :options="choices"
    :disabled="disabled"
    @keydown="radioKeydown"
    @update:model-value="change"
  />
  <div v-else-if="kind === 'checkbox-group'" class="option-checkboxes">
    <a-checkbox
      v-if="choices.length > 8"
      :model-value="all"
      :indeterminate="partial"
      :disabled="disabled"
      @change="toggleAll"
    >
      全选
    </a-checkbox>
    <a-checkbox-group
      :aria-label="field.label"
      :model-value="selected"
      :options="choices"
      :disabled="disabled"
      @update:model-value="change"
    />
  </div>
  <template v-else-if="kind === 'popup-options'">
    <a-input
      :aria-label="field.label"
      :model-value="labels"
      :disabled="disabled"
      readonly
      placeholder="全部"
      @click="openPopup"
    />
    <a-modal
      v-model:visible="popup"
      :title="'选择 - ' + field.label"
      width="var(--density-dialog-medium)"
      modal-class="option-modal"
      @ok="change(draft)"
    >
      <a-input v-model="search" aria-label="搜索选项" allow-clear />
      <a-checkbox-group v-model="draft" :options="available" class="option-popup-list" />
      <a-button
        @click="
          draft = orderedValues([...draft, ...available.map((c) => String(c.value))], choices)
        "
      >
        全选当前结果
      </a-button>
      <a-button @click="draft = []">清空</a-button>
    </a-modal>
  </template>
  <div
    v-else
    ref="tagHost"
    class="adaptive-select"
    :class="{
      'tags-counter-only': multiple && tagCount === 0,
      'tags-overflow': multiple && selected.length > tagCount,
    }"
    :style="{ '--tag-overflow': `' +${selected.length - tagCount}'` }"
  >
    <a-select
      :popup-container="popupContainer"
      :aria-label="field.label"
      :title="labels"
      :model-value="multiple ? selected : modelValue == null ? undefined : String(modelValue)"
      :options="multiple ? available : choices.filter((c) => !c.disabled)"
      :show-extra-options="false"
      :fallback-option="
        (value) =>
          choices.find((c) => c.value === value) ?? { value: String(value), label: String(value) }
      "
      :disabled="disabled"
      :multiple="multiple"
      :max-tag-count="Math.max(1, tagCount)"
      :format-label="
        (option) => (multiple && tagCount === 0 ? `+${selected.length}` : String(option.label))
      "
      tag-nowrap
      :filter-option="
        (input, option) =>
          `${option.label} ${option.value}`
            .toLocaleLowerCase()
            .includes(input.trim().toLocaleLowerCase())
      "
      :allow-search="!multiple"
      allow-clear
      :placeholder="query ? '全部' : '请选择'"
      @search="search = $event"
      @popup-visible-change="search = ''"
      @keydown.capture="keydown"
      @click.prevent
      @update:model-value="change"
    >
      <template v-if="multiple" #header>
        <div class="option-select-search">
          <a-input
            v-model="search"
            :aria-label="field.label + '搜索选项'"
            placeholder="搜索名称 / 编码"
            allow-clear
          />
        </div>
      </template>
      <template v-if="multiple" #footer>
        <div class="option-select-footer" @mousedown.prevent>
          <a-checkbox :model-value="all" :indeterminate="partial" @change="toggleAll">
            全选
          </a-checkbox>
          <span>已选 {{ selected.length }}</span>
          <a-button type="text" @click="change([])">清空</a-button>
        </div>
      </template>
    </a-select>
  </div>
</template>
