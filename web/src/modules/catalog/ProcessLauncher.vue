<script setup lang="ts">
// SYS_ACTION adproc (original addpi.jsp): open the 创建任务实例 dialog of a SYS_PROCESS from a
// configured button, reusing C's instance dialog (parameters, queue, generation).
import { onMounted, ref, watch } from 'vue'
import { api, type Model } from '../../api'
import ObjectActions from '../system/ObjectActions.vue'
import { Message } from '../../components/common/messages'
const props = defineProps<{ processId: number }>()
const emit = defineEmits<{ close: [] }>()
const record = ref<Record<string, unknown>>()
const mask = ref('')
const actions = ref<InstanceType<typeof ObjectActions>>()
let opened = false
onMounted(async () => {
  try {
    const [model, row] = await Promise.all([
      api<Model>('/meta/sys_process'),
      api<Record<string, unknown>>(`/data/sys_process/${props.processId}`),
    ])
    mask.value = model.mask
    record.value = row
  } catch (e) {
    Message.error((e as Error).message)
    emit('close')
  }
})
watch(actions, async (component) => {
  if (!component) return
  await component.prepareInstance()
  opened = true
})
watch(
  () => actions.value?.createOpen,
  (open) => {
    if (opened && !open) emit('close')
  },
)
</script>
<template>
  <div v-if="record" class="b-process-launcher">
    <ObjectActions
      :id="processId"
      ref="actions"
      table="sys_process"
      :record="record"
      :mask="mask"
    />
  </div>
</template>
<style scoped>
/* Only the instance dialog (teleported to body) is shown, not the record buttons. */
.b-process-launcher {
  display: none;
}
</style>
