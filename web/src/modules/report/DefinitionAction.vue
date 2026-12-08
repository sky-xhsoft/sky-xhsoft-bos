<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useExtensionContext } from '../../views/extensionContext'
import RuntimePanel from './RuntimePanel.vue'
import ReportActions from './ReportActions.vue'
import DefinitionEditor from './DefinitionEditor.vue'
const props = defineProps<{ id: number; table: string }>()
const { editor } = useExtensionContext()
const visible = ref(false)
const running = ref(false)
const query = computed(() => editor.model.value?.report_role === 'report.query')
watch(
  () => editor.listVersion.value,
  () => window.dispatchEvent(new Event('xhsky-policy-changed')),
)
async function saved() {
  visible.value = false
  await editor.refresh()
  window.dispatchEvent(new CustomEvent('xhsky-c-refresh', { detail: props.table }))
}
</script>
<template>
  <a-button
    v-if="query && editor.model.value?.mask.includes('M')"
    :disabled="editor.dirty.value || editor.saving.value || editor.loading.value"
    :title="editor.dirty.value ? '请先保存模板修改' : '维护当前模板的维度和度量'"
    @click="visible = true"
  >
    定义维度和度量
  </a-button>
  <a-button :disabled="editor.dirty.value || editor.saving.value" @click="running = true">
    运行报表
  </a-button>
  <ReportActions
    v-if="!query && editor.model.value?.mask.includes('M')"
    :id="id"
    :disabled="editor.dirty.value || editor.saving.value"
    @changed="editor.refresh()"
  />
  <a-modal
    :visible="running"
    title="多维查询"
    :width="1200"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :footer="false"
    @cancel="running = false"
  >
    <RuntimePanel v-if="running" :id="id" :query="query" from-editor />
  </a-modal>
  <DefinitionEditor
    v-if="visible"
    :id="id"
    :query="query"
    @close="visible = false"
    @saved="saved"
  />
</template>
