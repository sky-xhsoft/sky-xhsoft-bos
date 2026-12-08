<script setup lang="ts">
import type { ListFieldEditing } from '../../composables/listTypes'
import ReferencePicker from '../common/ReferencePicker.vue'
import InlineFieldDialog from './InlineFieldDialog.vue'
defineProps<{ picking?: ListFieldEditing; fieldEditing?: ListFieldEditing }>()
const emit = defineEmits<{
  referenceConfirmed: [value: unknown]
  fieldSaved: [value: unknown]
  close: [kind: 'reference' | 'field']
}>()
</script>
<template>
  <ReferencePicker
    v-if="picking"
    :visible="true"
    :field="picking.field"
    :multiple="!!picking.field.multiple"
    :model-value="picking.record[picking.field.key]"
    :reference-record="picking.record"
    @update:visible="!$event && emit('close', 'reference')"
    @confirm="emit('referenceConfirmed', $event)"
  />
  <InlineFieldDialog
    v-if="fieldEditing"
    :field="fieldEditing.field"
    :record="fieldEditing.record"
    @confirm="emit('fieldSaved', $event)"
    @cancel="emit('close', 'field')"
  />
</template>
