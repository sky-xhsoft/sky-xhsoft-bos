<script setup lang="ts">
import type { FieldGroup } from '../../api'
import ObjectForm from '../../components/object/ObjectForm.vue'
import WorkflowFields from './WorkflowFields.vue'
defineProps<{
  groups: FieldGroup[]
  readonly?: boolean
  columns?: number
  isNew: boolean
  dirty: boolean
  table: string
  parentTable?: string
}>()
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ save: []; dirty: []; jump: [table: string, id: number] }>()
</script>
<template>
  <ObjectForm
    v-model="form"
    :groups="groups"
    :readonly="readonly"
    :columns="columns"
    :is-new="isNew"
    :dirty="dirty"
    @save="emit('save')"
  >
    <WorkflowFields
      v-model="form"
      :groups="groups"
      :readonly="readonly"
      :is-new="isNew"
      :table="table"
      :parent-table="parentTable"
      @dirty="emit('dirty')"
      @jump="(table, id) => emit('jump', table, id)"
    />
  </ObjectForm>
</template>
