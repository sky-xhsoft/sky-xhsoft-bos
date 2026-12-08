<script setup lang="ts">
import { randomKey } from '../../api/randomKey'
import { onMounted, onUnmounted, ref } from 'vue'
import { useCloseGuard } from '../../components/common/closeScope'
import { api } from '../../api'
import { runScriptSteps } from '../catalog/scriptSteps'
import type { ActionEntry } from './menuActions'
const props = defineProps<{ entry: ActionEntry }>()
const emit = defineEmits<{ close: [] }>()
const error = ref(''),
  busy = ref(false),
  message = ref(''),
  parameters = ref<Record<string, string>>({})
const submitted = ref(false)
const guardClose = useCloseGuard(
  () => !submitted.value && Object.values(parameters.value).some((value) => !!value),
  () => busy.value,
)
function close() {
  guardClose(() => emit('close'))
}
const certificate = ref<Record<string, string>>()
const confirming = ref(false)
let disposed = false
let pending: { fingerprint: string; key: string } | undefined
async function run() {
  busy.value = true
  error.value = ''
  try {
    const fingerprint = JSON.stringify(parameters.value)
    if (pending?.fingerprint !== fingerprint) pending = { fingerprint, key: randomKey() }
    const result = await api<{ code: number; message: string; target?: string }>(
      `/b/actions/${props.entry.action_table}/${props.entry.action.id}/execute`,
      'POST',
      {
        ids: [],
        request_key: pending.key,
        confirmed: true,
        parameters: parameters.value,
      },
    )
    if (disposed) return
    pending = undefined
    submitted.value = true
    message.value = result.message
    if (result.code === 3 && result.target) {
      window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: result.target }))
      emit('close')
    }
    // 12: the page target of a url action; the shell opens it by its page key (X2a).
    if (result.code === 12 && result.target) {
      window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: JSON.parse(result.target) }))
      emit('close')
    }
    // Accordion scripts (原系统 AccordionAction): pc.navigate / popup_window … as page steps.
    if (result.code === 9 && result.target) {
      runScriptSteps(result.target, {
        title: props.entry.action.label,
        refresh: () => window.dispatchEvent(new Event('xhsky-policy-changed')),
        close: () => emit('close'),
      })
      message.value = ''
      emit('close')
    }
    if (result.code === 5 && result.target) {
      window.open(result.target, '_blank', 'noopener')
      emit('close')
    }
    if (result.code === 0) window.dispatchEvent(new Event('xhsky-policy-changed'))
  } catch (e) {
    if (!disposed) error.value = (e as Error).message
  } finally {
    if (!disposed) busy.value = false
  }
}
async function start() {
  if (!props.entry.action.enabled) {
    error.value = props.entry.action.reason
    return
  }
  if (props.entry.action.ui_effect === 'certificate.view') {
    busy.value = true
    try {
      const result = await api<Record<string, string>>('/f/certificate')
      if (!disposed) certificate.value = result
    } catch (e) {
      if (!disposed) error.value = (e as Error).message
    } finally {
      busy.value = false
    }
    return
  }
  if (props.entry.action.comments) {
    confirming.value = true
    return
  }
  if (!props.entry.action.parameters.length) await run()
}
async function confirm() {
  confirming.value = false
  if (!props.entry.action.parameters.length) await run()
}
onMounted(() => void start())
onUnmounted(() => {
  disposed = true
})
const labels: Record<string, string> = {
  status: '接入状态',
  customer: '客户',
  issuer: '签发者',
  serial: '证书序号',
  not_before: '有效期自',
  not_after: '有效期至',
  fingerprint: 'SHA-256指纹',
}
const statuses: Record<string, string> = {
  not_connected: '未接入授权服务',
  invalid: '本地公钥证书无效',
  local_public_certificate: '本地公钥证书（未验证授权）',
  outside_validity: '本地公钥证书不在有效期内',
}
</script>
<template>
  <a-modal
    :visible="true"
    :title="entry.action.label"
    width="var(--density-dialog-medium)"
    modal-class="f-menu-action-modal"
    @cancel="close"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <p v-if="busy" role="status">正在读取…</p>
    <template v-if="certificate">
      <a-alert>{{ certificate.message }}</a-alert>
      <dl class="f-certificate-fields">
        <template v-for="(label, key) in labels" :key="key">
          <dt>{{ label }}</dt>
          <dd>
            {{
              key === 'status'
                ? (statuses[certificate.status] ?? certificate.status)
                : certificate[key] || '—'
            }}
          </dd>
        </template>
      </dl>
      <p>只读信息页。未连接原客户授权校验服务，不提供授权写入或刷新操作。</p>
    </template>
    <template v-if="confirming">
      <p>{{ entry.action.comments }}</p>
    </template>
    <p v-if="message" role="status">{{ message }}</p>
    <template v-if="entry.action.parameters.length && !submitted && !confirming">
      <label v-for="p in entry.action.parameters" :key="p.key">
        {{ p.label }}{{ p.required ? ' *' : '' }}
        <a-input
          v-model="parameters[p.key]"
          :disabled="busy"
          :input-attrs="{ 'aria-label': p.label }"
        />
      </label>
    </template>
    <template #footer>
      <div class="dialog-actions">
        <a-button :disabled="busy" @click="close">
          {{ confirming || (entry.action.parameters.length && !submitted) ? '取消' : '关闭' }}
        </a-button>
        <a-button v-if="confirming" type="primary" @click="confirm">确定</a-button>
        <a-button
          v-else-if="entry.action.enabled && entry.action.parameters.length && !submitted"
          type="primary"
          :loading="busy"
          @click="run"
        >
          执行
        </a-button>
      </div>
    </template>
  </a-modal>
</template>
<style scoped>
:global(.f-menu-action-modal) {
  max-width: calc(100vw - 24px);
}
.f-certificate-fields {
  display: grid;
  grid-template-columns: 120px minmax(0, 1fr);
  gap: 12px;
  margin: 20px 0;
}
dt {
  color: var(--color-text-3);
}
dd {
  margin: 0;
  overflow-wrap: anywhere;
}
label {
  display: block;
  margin: 12px 0;
}
@media (max-width: 640px) {
  .f-certificate-fields {
    grid-template-columns: 90px minmax(0, 1fr);
  }
}
</style>
