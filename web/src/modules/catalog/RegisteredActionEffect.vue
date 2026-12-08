<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { api, type Model } from '../../api'
import ObjectManagement from './ObjectManagement.vue'
import ObjectActions from '../system/ObjectActions.vue'
import ReportActions from '../report/ReportActions.vue'
import DefinitionEditor from '../report/DefinitionEditor.vue'

const props = defineProps<{
  effect: string
  args?: Record<string, string>
  table: string
  id: number
  draft?: Record<string, unknown>
}>()
const emit = defineEmits<{ ready: []; refresh: []; open: [table: string, id: number] }>()
const record = ref<Record<string, unknown>>()
const mask = ref('')
const jobs = ref<InstanceType<typeof ObjectActions>>()
const report = ref<InstanceType<typeof ReportActions>>()
const definition = ref(props.effect === 'report.define')
const error = ref('')
const reportKeys = ['report.assign', 'report.recognize', 'report.plan', 'report.copy']

onMounted(async () => {
  try {
    if (props.effect.startsWith('identity.')) return
    if (props.effect === 'jobs.trigger.preview' && props.draft) {
      record.value = { ...props.draft, ...props.args }
      return
    }
    if (
      props.effect.startsWith('jobs.') ||
      ['notice.submit', 'notice.unsubmit', 'message.void', 'param.effective'].includes(props.effect)
    ) {
      const [model, saved] = await Promise.all([
        api<Model>(`/meta/${props.table}`),
        api<Record<string, unknown>>(`/data/${props.table}/${props.id}`),
      ])
      mask.value = model.mask
      record.value = props.effect === 'jobs.trigger.preview' ? { ...saved, ...props.args } : saved
      return
    }
    if (report.value) await report.value.open(props.effect.slice('report.'.length))
  } catch (e) {
    error.value = (e as Error).message
  }
  emit('ready')
})
watch(jobs, async (panel) => {
  if (!panel) return
  try {
    switch (props.effect) {
      case 'jobs.trigger.preview':
        panel.openDraftPreview()
        break
      case 'jobs.queue.status':
        await panel.queueStatus()
        break
      case 'jobs.instance.history':
        await panel.history()
        break
      case 'notice.submit':
      case 'notice.unsubmit':
        await panel.notice(props.effect.slice('notice.'.length))
        break
      case 'message.void':
        await panel.voidMessage()
        break
      case 'param.effective':
        await panel.parameterEffective()
        break
      case 'jobs.trigger.check':
        await panel.checkSaved()
        break
      case 'jobs.queue.control':
        await panel.queueControl()
        break
      case 'jobs.instance.create':
        await panel.prepareInstance()
        break
      case 'jobs.instance.run':
        await panel.runNow()
        break
    }
  } finally {
    emit('ready')
  }
})
function saved() {
  definition.value = false
  emit('refresh')
  window.dispatchEvent(new CustomEvent('xhsky-c-refresh', { detail: props.table }))
}
</script>
<template>
  <a-alert v-if="error" type="error">{{ error }}</a-alert>
  <ObjectManagement
    v-if="effect === 'identity.password' || effect === 'identity.permissions'"
    :id="id"
    :table="table"
    :effect="effect"
    @ready="emit('ready')"
    @refresh="emit('refresh')"
  />
  <ObjectActions
    v-if="record"
    :id="id"
    ref="jobs"
    :record="record"
    :mask="mask"
    :table="table"
    @open="(target, row) => emit('open', target, row)"
    @refresh="emit('refresh')"
  />
  <DefinitionEditor v-if="definition" :id="id" @close="definition = false" @saved="saved" />
  <ReportActions
    v-if="reportKeys.includes(effect)"
    :id="id"
    ref="report"
    @changed="emit('refresh')"
  >
    <template #default><span hidden /></template>
  </ReportActions>
</template>
