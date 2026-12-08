<script setup lang="ts">
import { ref, watch } from 'vue'
import { api, type Field, type Ref as Reference } from '../../api'
import ReferenceInput from '../../components/common/ReferenceInput.vue'
const props = defineProps<{ table: string; label: string }>()
const emit = defineEmits<{ select: [id: string]; error: [message: string] }>()
const field = ref<Field>()
const current = ref<Reference>()
watch(
  () => props.table,
  async (table, _, onCleanup) => {
    let active = true
    onCleanup(() => {
      active = false
    })
    field.value = undefined
    try {
      const model = await api<{ id: number }>(`/meta/${table}`)
      if (active)
        field.value = {
          id: 0,
          key: '',
          label: props.label,
          original: '',
          type: 'number',
          physical: true,
          mask: '1111111111',
          required: false,
          modifiable: true,
          obtain: 'object',
          default: null,
          reference: model.id,
          reference_name: table,
        }
    } catch (e) {
      if (active) emit('error', (e as Error).message)
    }
  },
  { immediate: true },
)
function choose(row: Reference | null) {
  current.value = row ?? undefined
  emit('select', row ? String(row.id) : '')
}
</script>
<template>
  <ReferenceInput
    v-if="field"
    :field="field"
    :current="current"
    @select="choose"
    @error="emit('error', $event)"
  />
</template>
