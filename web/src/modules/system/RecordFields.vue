<script setup lang="ts">
// Parameter values (typed-value) and notice recipients (line-list) use the configured
// field controls; this form only keeps select labels from re-opening their popup.
import { preventSelectLabelActivation } from './interaction'
import ObjectForm from '../../components/object/ObjectForm.vue'
import { type FieldGroup } from '../../api'
defineProps<{
  table: string
  form: Record<string, unknown>
  groups: FieldGroup[]
  isNew: boolean
  dirty: boolean
  readonly?: boolean
  columns?: number
}>()
const emit = defineEmits<{
  update: [value: Record<string, unknown>]
  dirty: []
  save: []
  jump: [table: string, id: number]
}>()
</script>
<template>
  <ObjectForm
    :model-value="form"
    :groups="groups"
    :is-new="isNew"
    :dirty="dirty"
    :readonly="readonly"
    :columns="columns"
    @click="preventSelectLabelActivation"
    @update:model-value="emit('update', $event)"
    @dirty="emit('dirty')"
    @save="emit('save')"
    @jump="(table, id) => emit('jump', table, id)"
  />
</template>
