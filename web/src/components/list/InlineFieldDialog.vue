<script setup lang="ts">
import { ref } from 'vue'
import { payload, type Field, type Model, type Row } from '../../api'
import FieldControl from '../common/FieldControl.vue'
import { prepareRichtextValidation } from '../common/richtextDisplay'
import { validateObject } from '../object/validation'

const props = defineProps<{ field: Field; record: Row }>()
const emit = defineEmits<{ confirm: [value: unknown]; cancel: [] }>()
// Keep a draft so cancelling an option change or upload does not mutate the row.
const draft = ref<unknown>(props.record[props.field.key] ?? null)
const error = ref('')
async function confirm() {
  const model = { fields: [props.field] } as Model
  try {
    await prepareRichtextValidation(model)
  } catch {
    error.value = '富文本校验器加载失败，请刷新重试'
    return false
  }
  const values = { [props.field.key]: draft.value }
  const isNew = props.record.id < 0
  error.value =
    validateObject(model, values, isNew, payload(model, values, isNew, props.record), props.record)[
      props.field.key
    ] ?? ''
  if (error.value) return false
  emit('confirm', draft.value)
  return true
}
</script>
<template>
  <a-modal
    :visible="true"
    :title="'编辑 - ' + field.label"
    width="var(--density-dialog-medium)"
    :on-before-ok="confirm"
    @cancel="emit('cancel')"
  >
    <FieldControl v-model="draft" :field="field" :reference-record="record" />
    <p v-if="error" class="field-error" role="alert">{{ error }}</p>
  </a-modal>
</template>
