<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'
import { metadataDraftMessage } from '../../api/metadataDraft'
import { getDefinition } from './definition'
import { downloadBlob } from './runtime'
import { useExtensionContext } from '../../views/extensionContext'
const props = defineProps<{ id?: number; disabled?: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { editor } = useExtensionContext()
const action = ref('')
const title = ref('')
const name = ref('')
const owner = ref<number>()
const xml = ref('')
const preview = ref('')
const revision = ref(0)
const busy = ref(false)
const error = ref('')
const recognized = ref(false)
const savedDraft = ref(false)
const actions: Record<string, string> = {
  copy: '快速复制',
  private: '私有另存为',
  assign: '指派创建人',
  recognize: '识别参数',
  plan: '查看报表SQL',
  generate: '生成报表语句',
  package: '报表迁移',
  clear: '清除生成包',
}
const menuActions = ['private', 'package', 'clear']
async function open(key: string) {
  if (!props.id) return
  action.value = key
  title.value = actions[key] ?? ''
  error.value = ''
  preview.value = ''
  name.value = ''
  xml.value = ''
  recognized.value = false
  savedDraft.value = false
  busy.value = true
  const current = editor.current.value
  owner.value =
    editor.model.value?.report_role === 'report.definition' && current?.id === props.id
      ? Number(editor.form.value.ownerid_assign) || undefined
      : undefined
  try {
    revision.value = (await getDefinition(props.id, false, key === 'plan')).revision
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function execute(apply = false) {
  if (!props.id) return
  busy.value = true
  error.value = ''
  try {
    const key = action.value === 'private' ? 'copy' : action.value
    const body =
      key === 'plan'
        ? { revision: revision.value, filters: [] }
        : {
            revision: revision.value,
            name: name.value,
            private: action.value === 'private',
            owner_id: owner.value,
            xml: xml.value,
            apply,
          }
    const data = await api<Record<string, unknown>>(
      `/e/config/templates/${props.id}/${key === 'plan' ? 'plan' : `actions/${key}`}`,
      'POST',
      body,
    )
    preview.value = JSON.stringify(data, null, 2)
    if (key === 'recognize') recognized.value = !apply
    if (key === 'package')
      downloadBlob(new Blob([preview.value], { type: 'application/json' }), '报表配置.json')
    if (key !== 'plan' && !(key === 'recognize' && !apply)) {
      savedDraft.value = key !== 'package'
      emit('changed')
      window.dispatchEvent(new Event('xhsky-policy-changed'))
      revision.value = (await getDefinition(props.id)).revision
    }
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
defineExpose({ open })
</script>
<template>
  <slot :open="open">
    <a-button :disabled="disabled" @click="open('generate')">生成报表语句</a-button>
    <a-dropdown @select="open(String($event))">
      <a-button :disabled="disabled">报表操作</a-button>
      <template #content>
        <a-doption v-for="item in menuActions" :key="item" :value="item">
          {{ actions[item] }}
        </a-doption>
      </template>
    </a-dropdown>
  </slot>
  <a-modal
    :visible="!!action"
    :title="title"
    :width="800"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    @cancel="!busy && (action = '')"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-alert v-if="savedDraft" type="success">{{ metadataDraftMessage }}</a-alert>
    <label v-if="['copy', 'private'].includes(action)">
      新模板名称
      <a-input
        v-model="name"
        :disabled="busy"
        :placeholder="action === 'copy' ? '留空时按当前名称自动编号' : undefined"
        :input-attrs="{ 'aria-label': '新模板名称' }"
      />
    </label>
    <label v-if="action === 'assign'">
      目标用户ID（也可在模板“指派创建人”字段选择后保存）
      <a-input-number
        v-model="owner"
        :min="1"
        :precision="0"
        :disabled="busy"
        :input-attrs="{ 'aria-label': '目标用户ID' }"
      />
    </label>
    <template v-if="action === 'recognize'">
      <p>
        粘贴JRXML参数声明。先预览新增、保留和冲突；应用只添加新参数。声明中的表达式和版式不会执行。
      </p>
      <a-textarea
        v-model="xml"
        :auto-size="{ minRows: 5, maxRows: 12 }"
        :disabled="busy"
        :textarea-attrs="{ 'aria-label': 'JRXML参数声明' }"
        @update:model-value="recognized = false"
      />
    </template>
    <p v-if="['generate', 'package'].includes(action)">
      生成包含版本、定义与摘要的结构化配置包。旧SQL、服务器路径、PRE和Jasper版式列为未迁移。
    </p>
    <p v-if="action === 'clear'">
      清除当前模板“报表模板下载”和“报表模板语句”页签中的生成包；如需保留，请先下载配置包。
    </p>
    <pre v-if="preview" class="ba-action-preview">{{ preview }}</pre>
    <template #footer>
      <a-button :disabled="busy" @click="action = ''">关闭</a-button>
      <a-button v-if="action === 'recognize' && recognized" :disabled="busy" @click="execute(true)">
        应用识别参数
      </a-button>
      <a-button type="primary" :loading="busy" @click="execute(false)">
        {{ action === 'recognize' ? '预览识别结果' : title }}
      </a-button>
    </template>
  </a-modal>
</template>
<style scoped>
.ba-action-preview {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 45vh;
  overflow: auto;
  background: var(--color-fill-2);
  padding: 12px;
}
</style>
