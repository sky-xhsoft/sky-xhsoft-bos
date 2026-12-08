<script setup lang="ts">
import { useLatestRequest } from '../../composables/useLatestRequest'
import { Message } from '../../components/common/messages'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api } from '../../api'
import type { PrintChoices, PrintQuery } from './PrintPanel.vue'
import PrintPanel from './PrintPanel.vue'

const props = defineProps<{
  table: string
  ids: (string | number)[]
  mode: 'O' | 'L'
  dirty?: boolean
  query?: PrintQuery
  loading?: boolean
}>()
const visible = ref(false)
const choices = ref<PrintChoices>()
const configured = computed(
  () => props.mode === 'L' || choices.value?.templates.some((t) => t.type === 'O'),
)
const ready = computed(() => (!!props.ids.length || !!props.query) && !props.loading)
let request = 0
const reads = useLatestRequest()
async function loadChoices() {
  const seq = ++request
  const signal = reads.start()
  choices.value = undefined
  visible.value = false
  if (props.mode === 'L') return
  try {
    const result = await api<PrintChoices>(`/bc/print/${props.table}/templates`, 'GET', undefined, {
      signal,
    })
    if (!signal.aborted && seq === request) choices.value = result
  } catch {
    // A missing/denied configuration must not leave an unusable toolbar button.
  }
}
watch(() => [props.table, props.mode], loadChoices, { immediate: true })
onMounted(() => window.addEventListener('xhsky-policy-changed', loadChoices))
onUnmounted(() => {
  ++request
  window.removeEventListener('xhsky-policy-changed', loadChoices)
})
watch(
  () => [props.table, props.ids.join(','), props.mode, props.dirty, props.query, props.loading],
  () => {
    visible.value = false
  },
)
function open() {
  if (!configured.value) return
  if (!ready.value || props.dirty) {
    Message.warning(props.dirty ? '请先保存修改再打印' : '请先选择要打印的记录')
    return
  }
  visible.value = true
}
defineExpose({ open })
</script>
<template>
  <a-button
    v-if="configured"
    :disabled="!ready || dirty"
    :title="dirty ? '请先保存修改再打印' : 'JRXML 模板打印'"
    @click="open"
  >
    打印
  </a-button>
  <a-modal
    v-model:visible="visible"
    title="打印"
    :width="960"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :footer="false"
    unmount-on-close
  >
    <PrintPanel :table="table" :ids="ids" :mode="mode" :query="ids.length ? undefined : query" />
  </a-modal>
</template>
