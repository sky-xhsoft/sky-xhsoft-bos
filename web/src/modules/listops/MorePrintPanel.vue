<script setup lang="ts">
import { ref } from 'vue'
import type { Artifact } from './types'
import PrintPanel, { type PrintTemplate } from '../print/PrintPanel.vue'
defineProps<{
  canExport: boolean
  jrxmlTemplates: PrintTemplate[]
  templates: { id: string; values: Record<string, unknown> }[]
  jrxmlChosen?: PrintTemplate
  modelName: string
  jrxmlIds: string[]
  object?: boolean
  artifact?: Artifact
}>()
const printChoice = defineModel<string>('choice')
const remember = defineModel<boolean>('remember', { required: true })
const frame = ref<HTMLIFrameElement>()
function print() {
  frame.value?.contentWindow?.print()
}
defineExpose({ print })
</script>
<template>
  <p>可用模板含自动打印模板（JRXML）与表格模板；JRXML 模板每次最多打印 100 条已保存记录。</p>
  <p v-if="!canExport">没有导出权限，表格模板不可用。</p>
  <div class="a-settings">
    <div class="a-setting">
      打印模板
      <a-select
        v-model="printChoice"
        popup-container=".a-more-modal"
        aria-label="打印模板"
        placeholder="没有模板"
      >
        <a-optgroup v-if="jrxmlTemplates.length" label="自动打印模板（JRXML）">
          <a-option
            v-for="item in jrxmlTemplates"
            :key="item.reference"
            :value="'jr:' + item.reference"
          >
            {{ item.name }} · {{ item.type === 'O' ? '单对象' : '列表'
            }}{{ item.fileurl ? '' : '（未上传文件）' }}
          </a-option>
        </a-optgroup>
        <a-optgroup v-if="templates.length" label="表格模板">
          <a-option v-for="row in templates" :key="row.id" :value="'tb:' + row.id">
            {{ String(row.values.name) }}
          </a-option>
        </a-optgroup>
      </a-select>
    </div>
  </div>
  <PrintPanel
    v-if="jrxmlChosen"
    :key="jrxmlChosen.reference"
    :table="modelName"
    :ids="jrxmlIds"
    :mode="object ? 'O' : 'L'"
    :template="jrxmlChosen.reference"
    :allow-fg="jrxmlChosen.allow_fg"
  />
  <template v-else>
    <a-space wrap>
      <a-checkbox v-model="remember">记住此表打印设置</a-checkbox>
    </a-space>
    <template v-if="artifact">
      <iframe
        ref="frame"
        title="打印预览"
        class="print-frame"
        :src="'/api/a/files/' + artifact.id + '?inline=1'"
      />

      <p>浏览器取消打印不会修改业务状态，也不会报告纸张已打印。</p>
    </template>
  </template>
</template>
<style scoped src="./morePanels.css"></style>
