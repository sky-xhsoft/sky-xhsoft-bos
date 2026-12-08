<script setup lang="ts">
import { computed } from 'vue'
import { preventSelectLabelActivation } from './interaction'
import type { Ref } from '../../api'
import { referenceText } from '../catalog/references'
import type { JobParameter } from './jobDialogTypes'
const props = defineProps<{
  visible: boolean
  formId: string
  busy: boolean
  error: string
  generated?: number
  parameters: JobParameter[]
  queues: Ref[]
}>()
const dialogClass = computed(() => `c-instance-modal-${props.formId}`)
const queue = defineModel<number>('queue')
const recordNo = defineModel<string>('recordNo', { required: true })
const parameterValues = defineModel<Record<string, string>>('values', { required: true })
const emit = defineEmits<{ create: []; openGenerated: []; cancel: [] }>()
</script>
<template>
  <a-modal
    :visible="visible"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    title="创建任务实例"
    :modal-class="['c-instance-modal', dialogClass]"
    width="var(--density-dialog-medium)"
    @cancel="emit('cancel')"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <form
      :id="formId"
      class="c-action-form"
      :inert="busy || !!generated"
      @submit.prevent="emit('create')"
    >
      <label @click="preventSelectLabelActivation">
        任务队列
        <a-select
          v-model="queue"
          aria-label="实例任务队列"
          :popup-container="`.${dialogClass}`"
          :options="queues.map((q) => ({ value: q.id, label: referenceText(q) }))"
        />
      </label>
      <label @click="preventSelectLabelActivation">
        记录标识
        <a-input v-model="recordNo" :input-attrs="{ 'aria-label': '实例记录标识' }" />
      </label>
      <label
        v-for="parameter in parameters"
        :key="parameter.name"
        @click="preventSelectLabelActivation"
      >
        {{ parameter.description }}{{ parameter.required ? ' *' : '' }}
        <a-textarea
          v-if="parameter.type === 'B'"
          v-model="parameterValues[parameter.name]"
          :aria-label="parameter.description"
        />
        <a-date-picker
          v-else-if="parameter.type === 'D'"
          v-model="parameterValues[parameter.name]"
          :popup-container="`.${dialogClass}`"
          :aria-label="parameter.description"
        />
        <a-input
          v-else
          v-model="parameterValues[parameter.name]"
          :input-attrs="{ 'aria-label': parameter.description }"
        />
      </label>
      <a-alert v-if="generated" type="success">任务已生成 #{{ generated }}</a-alert>
    </form>
    <template #footer>
      <div class="dialog-actions">
        <a-button :disabled="busy" @click="emit('cancel')">
          {{ generated ? '关闭' : '取消' }}
        </a-button>
        <a-button v-if="generated" type="primary" @click="emit('openGenerated')">打开任务</a-button>
        <a-button v-else type="primary" html-type="submit" :form="formId" :loading="busy">
          创建实例
        </a-button>
      </div>
    </template>
  </a-modal>
</template>
<style scoped src="./jobDialogs.css"></style>
