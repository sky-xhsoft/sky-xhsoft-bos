<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../api'
import ActionToolbar from '../../components/common/ActionToolbar.vue'
import MetaPublication from './MetaPublication.vue'
import CommandHelp from './CommandHelp.vue'
import CommandOnline from './CommandOnline.vue'
import {
  commandOutcome,
  commandStatus,
  commandTime,
  type Command,
  type CommandAudit,
  type MetadataRecord,
} from './systemCommandTypes'
import './systemCommands.css'

const props = defineProps<{ command: Command }>()
const emit = defineEmits<{ close: []; executed: []; jump: [record: MetadataRecord] }>()
const busy = ref(false)
const error = ref('')
const exported = ref(false)
const scope = ref('')
const audit = ref<CommandAudit[]>()
const auditError = ref('')
const auditBusy = ref(false)
let request = 0

const parameterLabels: Record<string, string> = {
  table: '范围',
  tables: '表数',
  version: '版本',
  issues: '校验问题',
  operation: '操作',
  user_id: '用户 ID',
  revoked: '撤销会话',
  users: '本页用户',
  filtered: '使用搜索',
  page: '页码',
}
function parameters(raw: CommandAudit['parameters']) {
  return Object.entries(raw)
    .map(
      ([key, value]) =>
        `${parameterLabels[key] ?? key} ${typeof value === 'boolean' ? (value ? '是' : '否') : value}`,
    )
    .join(' · ')
}

async function loadAudit() {
  const id = ++request
  auditBusy.value = true
  auditError.value = ''
  try {
    const events = await api<CommandAudit[]>(`/b/commands/${props.command.name}/audit`)
    if (id === request) audit.value = events
  } catch (e) {
    if (id === request) auditError.value = (e as Error).message
  } finally {
    if (id === request) auditBusy.value = false
  }
}

function executed() {
  emit('executed')
  void loadAudit()
}

async function download() {
  if (busy.value) return
  busy.value = true
  exported.value = false
  error.value = ''
  try {
    const table = scope.value.trim()
    const query = table ? '?' + new URLSearchParams({ table }).toString() : ''
    const snapshot = await api<unknown>('/b/commands/EXPORT_SCHEMA' + query)
    const url = URL.createObjectURL(
      new Blob([JSON.stringify(snapshot)], { type: 'application/json' }),
    )
    const link = document.createElement('a')
    link.href = url
    link.download = 'xhsky-published-metadata.json'
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
    exported.value = true
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
    executed()
  }
}

function close() {
  if (!busy.value) emit('close')
}

onMounted(loadAudit)
</script>

<template>
  <a-modal
    :visible="true"
    :title="command.label"
    width="var(--density-dialog-medium)"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    modal-class="system-command-modal"
    :mask-closable="false"
    :esc-to-close="!busy"
    :closable="!busy"
    @cancel="close"
  >
    <div class="command-section">
      <div class="command-intro">
        <a-tag :color="commandStatus[command.status].color">
          {{ commandStatus[command.status].label }}
        </a-tag>
        <span>{{ command.name }}</span>
      </div>
      <MetaPublication
        v-if="command.name === 'RELOAD_SCHEMA'"
        @executed="executed"
        @busy="busy = $event"
        @jump="emit('jump', $event)"
      />
      <CommandOnline
        v-else-if="command.name === 'LOGINUSER_LIST'"
        @executed="executed"
        @busy="busy = $event"
      />
      <CommandHelp v-else-if="command.name === 'WIKI'" @executed="executed" />
      <section
        v-else-if="command.name === 'EXPORT_SCHEMA'"
        aria-label="导出快照"
        class="command-section"
      >
        <p>
          {{ command.reason }} 文件格式为
          <code>xhsky-published-layout-v1</code>
        </p>
        <small class="command-muted">
          文件名 xhsky-published-metadata.json。业务数据、个人视图和数据库脚本均不在导出范围内。
        </small>
        <details>
          <summary>限定导出范围</summary>
          <label class="command-field">
            <span>表的技术名称（留空导出全部可读表）</span>
            <a-input v-model="scope" placeholder="例如 SYS_TABLE" :disabled="busy" />
          </label>
        </details>
        <a-alert v-if="error" type="error" role="alert">{{ error }}</a-alert>
        <a-alert v-if="exported" type="success" role="status">已生成快照并开始下载</a-alert>
        <ActionToolbar>
          <a-button type="primary" :loading="busy" @click="download">下载已发布元数据快照</a-button>
        </ActionToolbar>
      </section>
      <details class="command-audit">
        <summary>最近执行记录</summary>
        <p v-if="auditBusy && !audit" role="status">正在读取执行记录…</p>
        <a-alert v-if="auditError" type="error" role="alert">{{ auditError }}</a-alert>
        <a-button v-if="auditError" size="small" @click="loadAudit">重试执行记录</a-button>
        <a-empty v-if="!auditBusy && !auditError && !audit?.length" description="暂无执行记录" />
        <ul v-if="audit?.length" class="command-entries">
          <li v-for="(event, i) in audit" :key="i">
            <div>
              <strong>{{ commandOutcome(event.status) }}</strong>
              · {{ commandTime(event.at) }} · {{ event.actor }}
            </div>
            <small v-if="parameters(event.parameters)" class="command-muted">
              {{ parameters(event.parameters) }}
            </small>
          </li>
        </ul>
      </details>
    </div>
    <template #footer>
      <a-button :disabled="busy" @click="close">关闭</a-button>
    </template>
  </a-modal>
</template>
