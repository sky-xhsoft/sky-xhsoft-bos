<script setup lang="ts">
import type { FieldGroup } from '../../api'
import RecordFields from './RecordFields.vue'
defineProps<{
  parentTable?: string
  table: string
  groups: FieldGroup[]
  isNew: boolean
  dirty: boolean
  readonly?: boolean
  columns?: number
}>()
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ save: []; dirty: []; jump: [table: string, id: number] }>()
</script>
<template>
  <RecordFields
    :table="table"
    :form="form"
    :groups="groups"
    :columns="columns"
    :dirty="dirty"
    :is-new="isNew"
    :readonly="readonly"
    @update="form = $event"
    @dirty="emit('dirty')"
    @save="emit('save')"
    @jump="(table, id) => emit('jump', table, id)"
  />
</template>
