<script setup lang="ts">
// Workflow definitions use the configured field controls (SYS_COLUMN.DISPLAYTYPE /
// DISPLAY_PROPS); a child row keeps its parent reference fixed.
import { editable, type FieldGroup, type Field } from '../../api'
import ObjectFields from '../../components/object/ObjectFields.vue'
import FieldControl from '../../components/common/FieldControl.vue'
const props = defineProps<{
  readonly?: boolean
  groups: FieldGroup[]
  isNew: boolean
  parentTable?: string
  table: string
}>()
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ dirty: []; jump: [table: string, id: number] }>()
const allFields = () => props.groups.flatMap((g) => g.fields)
function disabled(field: Field) {
  return (
    props.readonly ||
    !editable(field, props.isNew) ||
    (!!props.parentTable && field.reference_name === props.parentTable)
  )
}
</script>
<template>
  <ObjectFields
    v-model="form"
    :groups="groups"
    :is-new="isNew"
    :readonly="readonly"
    @dirty="emit('dirty')"
    @jump="(table, id) => emit('jump', table, id)"
  >
    <template #field="{ field, update }">
      <FieldControl
        :field="field"
        :reference-record="form"
        :siblings="allFields()"
        :model-value="form[field.key]"
        :readonly="disabled(field)"
        @update:model-value="update(field.key, $event)"
        @jump="(table, id) => emit('jump', table, id)"
      />
    </template>
  </ObjectFields>
</template>
