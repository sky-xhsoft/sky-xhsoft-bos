<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, editable, type FieldGroup } from '../../api'
import ObjectForm from '../../components/object/ObjectForm.vue'
import ObjectFields from '../../components/object/ObjectFields.vue'
import FieldControl from '../../components/common/FieldControl.vue'
import { useExtensionContext } from '../../views/extensionContext'
import { preventSelectLabelActivation } from '../system/interaction'
defineProps<{
  table?: string
  parentTable?: string
  groups: FieldGroup[]
  isNew: boolean
  dirty: boolean
  readonly?: boolean
  columns?: number
}>()
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ dirty: []; save: []; jump: [table: string, id: number] }>()
const sources = ref<{ table: string; label: string }[]>([])
const error = ref('')
const {
  editor: { model },
} = useExtensionContext()
const targets = computed(() => model.value?.source_options?.target ?? [])
const nameField = computed(() => model.value?.fields.find((field) => field.key === 'name'))
onMounted(async () => {
  if (model.value?.source_key !== 'favorites.menu') return
  try {
    sources.value = await api('/menu')
  } catch (e) {
    error.value = (e as Error).message
  }
})
function selectSource(value: unknown) {
  form.value = {
    ...form.value,
    table: value,
    link: 'table:' + value,
    ...(nameField.value && editable(nameField.value, true)
      ? { name: sources.value.find((source) => source.table === value)?.label }
      : {}),
  }
  emit('dirty')
}
</script>
<template>
  <a-alert v-if="error" type="error">{{ error }}</a-alert>
  <ObjectForm
    v-model="form"
    :groups="groups"
    :is-new="isNew"
    :dirty="dirty"
    :readonly="readonly"
    :columns="columns"
    @save="emit('save')"
    @click="preventSelectLabelActivation"
  >
    <ObjectFields
      v-model="form"
      :groups="groups"
      :is-new="isNew"
      :readonly="readonly"
      @dirty="emit('dirty')"
    >
      <template #field="{ field, update }">
        <span v-if="readonly || !editable(field, isNew)" class="field-readonly">
          {{
            field.key === 'table'
              ? (sources.find((s) => s.table === form.table)?.label ?? form.table)
              : ['active', 'public'].includes(field.key)
                ? form[field.key]
                  ? '是'
                  : '否'
                : field.key === 'target'
                  ? targets.find((t) => t.value === form.target)?.label
                  : (form[field.key] ?? '—')
          }}
        </span>
        <a-select
          v-else-if="field.key === 'table'"
          :model-value="form.table as string"
          :aria-label="field.label"
          popup-container=".object-modal"
          allow-search
          :options="sources.map((s) => ({ value: s.table, label: s.label }))"
          @update:model-value="selectSource"
        />
        <a-select
          v-else-if="field.key === 'target'"
          :model-value="form.target as string"
          :aria-label="field.label"
          popup-container=".object-modal"
          :options="targets"
          @update:model-value="update('target', $event)"
        />
        <a-checkbox
          v-else-if="['public', 'active'].includes(field.key)"
          :model-value="!!form[field.key]"
          @update:model-value="update(field.key, $event)"
        >
          {{ field.label }}
        </a-checkbox>
        <FieldControl
          v-else
          :field="field"
          :model-value="form[field.key]"
          @update:model-value="update(field.key, $event)"
        />
      </template>
    </ObjectFields>
  </ObjectForm>
</template>
