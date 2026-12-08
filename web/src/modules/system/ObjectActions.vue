<script setup lang="ts">
import CronPreviewDialog from './CronPreviewDialog.vue'
import JobInstanceDialog from './JobInstanceDialog.vue'
import JobRunDialog from './JobRunDialog.vue'
import { randomKey } from '../../api/randomKey'
import { useCloseGuard } from '../../components/common/closeScope'
import { onUnmounted, ref, watch, useId } from 'vue'
import { Message } from '../../components/common/messages'
import { api, type Ref, type Model } from '../../api'
import { referenceParams } from '../catalog/references'
import { submitConfirmed } from './options'
const instanceFormID = useId()
const resolutionFormID = useId()
const props = defineProps<{
  table: string
  id: number | null
  record: Record<string, unknown>
  mask: string
}>()
const emit = defineEmits<{ refresh: []; open: [table: string, id: number] }>()
const error = ref('')
const busy = ref(false)
const preview = ref<Record<string, unknown>>()
const previewOpen = ref(false)
const previewDraft = ref('')
const previewZone = ref('UTC')
const createOpen = ref(false)
const parameters = ref<
  { name: string; description: string; type: string; required: boolean; default: string | null }[]
>([])
const parameterValues = ref<Record<string, string>>({})
const queues = ref<Ref[]>([])
const queue = ref<number>()
const recordNo = ref('')
const generated = ref<number>()
const runOpen = ref(false)
const runs = ref<{ id: number; status: string; message: string }[]>([])
const run = ref<Record<string, unknown>>()
const logs = ref<{ seq: number; at: string; level: string; message: string }[]>([])
const effective = ref<Record<string, unknown>>()
const queueState = ref<Record<string, unknown>>()
const resolution = ref({ outcome: 'failed', reason: '', receipt: '' })
const initialInstance = ref('')
const initialPreview = ref('')
const initialResolution = ref('')
const instanceDraft = () => JSON.stringify([queue.value, recordNo.value, parameterValues.value])
const previewInput = () => JSON.stringify([previewDraft.value, previewZone.value])
const resolutionDraft = () => JSON.stringify(resolution.value)
const guardInstance = useCloseGuard(
  () => createOpen.value && !generated.value && instanceDraft() !== initialInstance.value,
  () => createOpen.value && busy.value,
)
const guardPreview = useCloseGuard(
  () => previewOpen.value && previewInput() !== initialPreview.value,
  () => previewOpen.value && busy.value,
)
const guardRun = useCloseGuard(
  () =>
    runOpen.value &&
    run.value?.status === 'unknown' &&
    resolutionDraft() !== initialResolution.value,
  () => runOpen.value && busy.value,
)
function closeInstance() {
  guardInstance(() => {
    createOpen.value = false
  })
}
function closePreview() {
  guardPreview(() => {
    previewOpen.value = false
  })
}
function closeRun() {
  guardRun(() => {
    runOpen.value = false
  })
}
async function selectRun(id: string) {
  guardRun(() => {
    resetResolution()
    void pollRun(id)
  })
}
function resetResolution() {
  resolution.value = { outcome: 'failed', reason: '', receipt: '' }
  initialResolution.value = resolutionDraft()
}
let timer: ReturnType<typeof setTimeout> | undefined
let controller: AbortController | undefined
function key() {
  return randomKey()
}
async function perform(fn: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await fn()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function action(path: string, extra?: unknown) {
  return api<Record<string, unknown>>(path, 'POST', extra ?? { version: props.record.version }, {
    headers: { 'Idempotency-Key': key() },
  })
}
function openDraftPreview() {
  previewDraft.value = String(props.record.cron || '')
  previewZone.value = String(props.record.timezone || 'UTC')
  preview.value = undefined
  initialPreview.value = previewInput()
  previewOpen.value = true
}
function openGenerated() {
  if (!generated.value) return
  createOpen.value = false
  emit('open', 'sys_pinstance', generated.value)
}
async function checkSaved() {
  await perform(async () => {
    preview.value = await action(`/c/jobs/triggers/${props.id}/check`)
    initialPreview.value = previewInput()
    previewOpen.value = true
  })
}
async function previewExpression() {
  await perform(async () => {
    preview.value = await action('/c/jobs/cron/preview', {
      cron: previewDraft.value,
      timezone: previewZone.value,
      count: 5,
    })
  })
}
async function queueControl() {
  await perform(async () => {
    const start = !props.record.enabled
    await action(`/c/jobs/queues/${props.id}/${start ? 'start' : 'stop'}`)
    Message.success(start ? '队列已启动' : '已请求停止；运行中的任务将协作取消')
    emit('refresh')
  })
}
async function prepareInstance() {
  await perform(async () => {
    parameters.value = await api(`/c/jobs/processes/${props.id}/parameters`)
    const instance = await api<Model>('/meta/sys_pinstance')
    const field = instance.fields.find((field) => field.key === 'sys_processqueue_id')
    if (!field) throw new Error('任务队列引用不可访问')
    queues.value = await api(
      `/references/12237?limit=100${referenceParams(field, { sys_process_id: props.id })}`,
    )
    queue.value = queues.value[0]?.id
    recordNo.value = ''
    generated.value = undefined
    parameterValues.value = Object.fromEntries(
      parameters.value.map((p) => [p.name, p.default ?? '']),
    )
    initialInstance.value = instanceDraft()
    createOpen.value = true
  })
}
/** SYS_ACTION adproc (addpi.jsp) opens this dialog without the 创建实例 button. */
defineExpose({
  prepareInstance,
  createOpen,
  checkSaved,
  queueControl,
  runNow,
  openDraftPreview,
  queueStatus,
  history,
  notice,
  voidMessage,
  parameterEffective,
})
async function createInstance() {
  await perform(async () => {
    const result = await action(`/c/jobs/processes/${props.id}/instances`, {
      queue_id: queue.value,
      version: props.record.version,
      record_no: recordNo.value,
      params: parameterValues.value,
    })
    generated.value = Number(result.instance_id)
    Message.success('任务已生成')
  })
}
async function pollRun(id: string) {
  clearTimeout(timer)
  controller?.abort()
  controller = new AbortController()
  try {
    run.value = await api(`/c/jobs/runs/${id}`, 'GET', undefined, { signal: controller.signal })
    logs.value = await api(`/c/jobs/runs/${id}/logs`, 'GET', undefined, {
      signal: controller.signal,
    })
    if (runOpen.value && ['queued', 'running', 'retry_wait'].includes(String(run.value?.status)))
      timer = setTimeout(() => pollRun(id), 400)
  } catch (e) {
    if ((e as Error).name !== 'AbortError') error.value = (e as Error).message
  }
}
async function runNow() {
  await perform(async () => {
    const result = await action(`/c/jobs/instances/${props.id}/run-now`)
    resetResolution()
    runOpen.value = true
    await pollRun(String(result.run_id))
  })
}
async function history() {
  await perform(async () => {
    runs.value = await api(`/c/jobs/instances/${props.id}/runs`)
    resetResolution()
    runOpen.value = true
    if (runs.value[0]) await pollRun(String(runs.value[0].id))
  })
}
async function cancelRun() {
  await perform(async () => {
    await action(`/c/jobs/runs/${run.value?.id}/cancel`, { version: run.value?.version })
    await pollRun(String(run.value?.id))
  })
}
async function retryRun() {
  await perform(async () => {
    const value = await action(`/c/jobs/runs/${run.value?.id}/retry`, {})
    await pollRun(String(value.run_id))
  })
}
async function notice(actionName: string) {
  if (!submitConfirmed('确认执行通知单操作？')) return
  await perform(async () => {
    const value = await action(`/c/notices/${props.id}/${actionName}`)
    Message.success(String(value.message || '操作已受理，发送采用本地记录器'))
    if (value.run_id) {
      resetResolution()
      runOpen.value = true
      await pollRun(String(value.run_id))
    }
    emit('refresh')
  })
}

async function voidMessage() {
  await perform(async () => {
    await action(`/c/messages/${props.id}/active`, {
      version: props.record.version,
      active: props.record.isactive !== 'Y',
    })
    emit('refresh')
  })
}
async function resolveRun() {
  if (!submitConfirmed('核对依据已确认，保存结论并解除队列阻塞？')) return
  await perform(async () => {
    await action(`/c/jobs/runs/${run.value?.id}/resolve`, {
      version: run.value?.version,
      ...resolution.value,
    })
    initialResolution.value = resolutionDraft()
    await pollRun(String(run.value?.id))
    emit('refresh')
  })
}
async function queueStatus() {
  await perform(async () => {
    queueState.value = await api(`/c/jobs/queues/${props.id}/status`)
  })
}
async function parameterEffective() {
  await perform(async () => {
    effective.value = await api(`/c/parameters/${props.id}/effective?table=${props.table}`)
  })
}
watch(
  () => runOpen.value,
  (value) => {
    if (!value) {
      clearTimeout(timer)
      controller?.abort()
      emit('refresh')
    }
  },
)
onUnmounted(() => {
  clearTimeout(timer)
  controller?.abort()
})
</script>
<template>
  <div class="c-actions">
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-alert v-if="queueState" type="info">
      调度：{{ queueState.scheduler_state }}；执行：{{ queueState.execution_state ?? '空闲' }}；
      下次：{{ queueState.next_fire_at ?? '未安排' }}；{{ queueState.lastmsg }}
    </a-alert>
    <a-alert v-if="effective" type="info">
      保存值：{{ effective.saved_value }}；生效方式：{{ effective.apply_mode }}；运行值：{{
        effective.effective_value ?? '尚未确认'
      }}；{{ effective.restart_required ? '需重启对应worker' : '按已登记消费者生效' }}
    </a-alert>
  </div>
  <CronPreviewDialog
    v-model:draft="previewDraft"
    v-model:zone="previewZone"
    :visible="previewOpen"
    :preview="preview"
    :busy="busy"
    :error="error"
    @preview="previewExpression"
    @cancel="closePreview"
  />
  <JobInstanceDialog
    v-model:queue="queue"
    v-model:record-no="recordNo"
    v-model:values="parameterValues"
    :visible="createOpen"
    :form-id="instanceFormID"
    :busy="busy"
    :error="error"
    :generated="generated"
    :parameters="parameters"
    :queues="queues"
    @create="createInstance"
    @open-generated="openGenerated"
    @cancel="closeInstance"
  />
  <JobRunDialog
    v-model:resolution="resolution"
    :visible="runOpen"
    :form-id="resolutionFormID"
    :busy="busy"
    :error="error"
    :run="run"
    :runs="runs"
    :logs="logs"
    :can-resolve="mask.includes('M')"
    @resolve="resolveRun"
    @select="selectRun"
    @cancel-run="cancelRun"
    @retry="retryRun"
    @close="closeRun"
  />
</template>
<style scoped src="./jobDialogs.css"></style>
