<script setup lang="ts">
// Generic 提交 (original ListSubmit / submitObject) for tables with S and a STATUS column:
// shown while the record is unsubmitted (status 1); the server runs the table's submit
// program (PROC_SUBMIT or <TABLE>SUBMIT). Tables with their own submit are skipped.
import { computed, ref } from 'vue'
import { Modal } from '@arco-design/web-vue'
import { postDocumentCommand } from '../../modules/workflow/runtime'
import type { Model } from '../../api'
import { Message } from '../common/messages'
const props = defineProps<{
  model: Model
  table: string
  id: number
  status: unknown
  version?: unknown
  dirty?: boolean
  save?: () => Promise<boolean | undefined>
}>()
const emit = defineEmits<{ refresh: [] }>()
const busy = ref(false)
const shown = computed(
  () =>
    !props.model.submit_capability &&
    props.model.mask.includes('S') &&
    props.model.fields.some(
      (f) => f.key === (props.model.workflow_roles?.status || 'status') && f.physical,
    ) &&
    Number(props.status) === 1,
)
function submit() {
  Modal.confirm({
    title: '提交',
    content: '提交后不能再修改，确定提交吗？',
    onOk: async () => {
      busy.value = true
      try {
        if (props.dirty && props.save && !(await props.save())) return
        const result = await postDocumentCommand(
          `/data/${props.table}/${props.id}/submit`,
          !!props.model.workflow_roles,
          props.version,
        )
        Message.success(result.message || '提交成功')
        emit('refresh')
      } catch (e) {
        Message.error((e as Error).message)
      } finally {
        busy.value = false
      }
    },
  })
}
</script>
<template>
  <a-button v-if="shown" :loading="busy" @click="submit">提交</a-button>
</template>
