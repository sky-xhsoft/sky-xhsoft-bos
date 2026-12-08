<script setup lang="ts">
import { preventSelectLabelActivation } from './interaction'
import type { JobResolution, JobRunRow, JobRunLog } from './jobDialogTypes'
defineProps<{
  visible: boolean
  formId: string
  busy: boolean
  error: string
  run?: Record<string, unknown>
  runs: JobRunRow[]
  logs: JobRunLog[]
  canResolve: boolean
}>()
const resolution = defineModel<JobResolution>('resolution', { required: true })
const emit = defineEmits<{
  resolve: []
  select: [id: string]
  cancelRun: []
  retry: []
  close: []
}>()
</script>
<template>
  <a-modal
    :visible="visible"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    title="任务运行与日志"
    modal-class="c-run-modal"
    width="var(--density-dialog-medium)"
    @cancel="emit('close')"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <div v-if="run" class="c-run-summary">
      <p data-testid="c-run-status">
        状态：{{ run.status }}；结果：{{ run.result ?? '等待结果' }}；尝试：{{ run.attempt_count }}
      </p>
      <p>{{ run.message }}</p>
      <a-alert v-if="run.status === 'unknown'" type="warning">
        结果待核对，队列保持阻塞；停止调度不代表消除了外部副作用。
      </a-alert>
      <form
        v-if="run.status === 'unknown' && canResolve"
        :id="formId"
        class="c-action-form"
        :inert="busy"
        @submit.prevent="emit('resolve')"
      >
        <label @click="preventSelectLabelActivation">
          核对结论
          <a-select
            v-model="resolution.outcome"
            popup-container=".c-run-modal"
            :options="[
              { value: 'failed', label: '已核对失败' },
              { value: 'succeeded', label: '已核对成功' },
            ]"
          />
        </label>
        <label @click="preventSelectLabelActivation">
          核对说明
          <a-textarea v-model="resolution.reason" />
        </label>
        <label @click="preventSelectLabelActivation">
          回执依据
          <a-input v-model="resolution.receipt" :input-attrs="{ 'aria-label': '回执依据' }" />
        </label>
      </form>
    </div>
    <ul class="c-run-logs">
      <li v-for="log in logs" :key="log.seq">{{ log.at }} · {{ log.level }} · {{ log.message }}</li>
    </ul>
    <a-button v-for="item in runs" :key="item.id" @click="emit('select', String(item.id))">
      #{{ item.id }} {{ item.status }}
    </a-button>
    <template #footer>
      <div class="dialog-actions">
        <div v-if="run" class="dialog-secondary">
          <a-button
            v-if="['queued', 'running', 'retry_wait'].includes(String(run.status))"
            :loading="busy"
            @click="emit('cancelRun')"
          >
            取消任务
          </a-button>
          <a-button
            v-if="
              run.retry_safe && ['failed', 'timed_out', 'cancelled'].includes(String(run.status))
            "
            :loading="busy"
            @click="emit('retry')"
          >
            重试任务
          </a-button>
        </div>
        <a-button :disabled="busy" @click="emit('close')">
          {{ run?.status === 'unknown' ? '取消' : '关闭' }}
        </a-button>
        <a-button
          v-if="run?.status === 'unknown' && canResolve"
          type="primary"
          html-type="submit"
          :form="formId"
          :loading="busy"
        >
          保存核对结论
        </a-button>
      </div>
    </template>
  </a-modal>
</template>
<style scoped src="./jobDialogs.css"></style>
