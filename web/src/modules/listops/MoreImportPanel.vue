<script setup lang="ts">
// 更多 → 导入: mode and data start row, template and file, then validation before anything is written.
// Columns are matched to fields by their header; a header that matches no field is rejected by the
// server when the file is checked, so no mapping is asked for here.
import { computed, ref } from 'vue'
import type { Capabilities, Plan } from './types'
const props = defineProps<{
  caps?: Capabilities
  fileName?: string
  sheet: string
  plan?: Plan
  invalidRows: Plan['rows']
}>()
const mode = defineModel<string>('mode', { required: true })
const uniqueKey = defineModel<string>('uniqueKey', { required: true })
const strategy = defineModel<string>('strategy', { required: true })
const startRow = defineModel<number>('startRow', { required: true })
const startColumn = defineModel<number>('startColumn', { required: true })
const skipRows = defineModel<number>('skipRows', { required: true })
const separator = defineModel<string>('separator', { required: true })
const ignoreEmpty = defineModel<boolean>('ignoreEmpty', { required: true })
const skipInvalid = defineModel<boolean>('skipInvalid', { required: true })
const background = defineModel<boolean>('background', { required: true })
const emit = defineEmits<{ chooseFile: [file: File]; template: []; validate: [] }>()
const fileInput = ref<HTMLInputElement>()

function selectFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) emit('chooseFile', file)
}

function dropFile(event: DragEvent) {
  const file = event.dataTransfer?.files[0]
  if (file) emit('chooseFile', file)
}

const invalid = computed(() => props.invalidRows.length)
const total = computed(() => props.plan?.rows.length ?? 0)
const uniqueKeyOptions = computed(() => {
  const schema = props.caps?.schema
  return schema?.unique_keys.map((keys) => ({
    value: keys.join(','),
    label: keys
      .map((key) => schema.fields.find((field) => field.key === key)?.label || key)
      .join(' + '),
  }))
})
</script>
<template>
  <div class="io import">
    <section class="io-card" aria-label="导入设置">
      <h4 class="io-title">
        <span class="io-step">1</span>
        导入设置
      </h4>
      <div class="io-row">
        <div class="io-field io-grow">
          <span class="io-label">导入模式</span>
          <a-select v-model="mode" popup-container=".a-more-modal" aria-label="导入模式">
            <a-option v-if="caps?.create" value="create">新增</a-option>
            <a-option v-if="caps?.modify" value="update">按主键/业务键更新</a-option>
            <a-option v-if="caps?.create && caps?.modify" value="upsert">唯一键冲突时更新</a-option>
          </a-select>
        </div>
        <div class="io-field io-narrow">
          <span class="io-label" title="第 1 行是表头">数据起始行</span>
          <a-input-number v-model="startRow" aria-label="数据起始行" :min="2" />
        </div>
        <div class="io-field io-grow">
          <span class="io-label">失败处理</span>
          <a-select
            v-model="strategy"
            popup-container=".a-more-modal"
            aria-label="失败处理"
            :options="[
              { value: 'per-row', label: '逐行处理，成功行保留' },
              { value: 'atomic', label: '全部成功才保存' },
            ]"
          />
        </div>
        <div class="io-field io-grow">
          <span class="io-label">
            更新唯一键
            <span v-if="mode !== 'update'">（仅按主键/业务键更新时可选）</span>
          </span>
          <a-select
            v-if="mode === 'update'"
            v-model="uniqueKey"
            popup-container=".a-more-modal"
            aria-label="更新唯一键"
            :options="uniqueKeyOptions"
          />
          <a-select
            v-else
            disabled
            placeholder="选择唯一键"
            aria-label="更新唯一键（仅按主键/业务键更新时可选）"
          />
        </div>
      </div>
      <a-collapse :bordered="false">
        <a-collapse-item key="advanced" header="高级设置">
          <div class="io-row">
            <div class="io-field io-narrow">
              <span class="io-label">开始列（1 起算）</span>
              <a-input-number v-model="startColumn" aria-label="开始列" :min="1" />
            </div>
            <div class="io-field io-narrow">
              <span class="io-label">起始位置后跳过行数</span>
              <a-input-number v-model="skipRows" aria-label="起始位置后跳过行数" :min="0" />
            </div>
            <div class="io-field io-grow">
              <span class="io-label">文本分隔符</span>
              <a-input v-model="separator" aria-label="文本分隔符" />
            </div>
          </div>
          <a-checkbox v-model="ignoreEmpty">更新时忽略空单元格</a-checkbox>
        </a-collapse-item>
      </a-collapse>
    </section>

    <section class="io-card" aria-label="模板与文件">
      <h4 class="io-title">
        <span class="io-step">2</span>
        下载模板并选择文件
      </h4>
      <div class="io-row io-two">
        <div class="io-template">
          <p class="io-hint-strong">模板</p>
          <p class="io-hint">
            表头是字段名称，
            <span class="io-required">红色为必填</span>
            。空单元格导入为空字符串（选项字段须填有效选项）；要清空字段请填
            <code>#NULL#</code>
            ；数字与前导零按文本保留。
          </p>
          <a-button type="outline" @click="emit('template')">下载模板（XLS）</a-button>
        </div>
        <div class="io-drop" @dragover.prevent @drop.prevent="dropFile">
          <input
            ref="fileInput"
            hidden
            type="file"
            accept=".xls,.xlsx,.csv,.txt"
            @change="selectFile"
          />
          <span class="io-drop-title">将文件拖到此处</span>
          <span class="io-hint">支持 .xls .xlsx .csv .txt，最大 20 MB</span>
          <div v-if="fileName" class="io-file-details" role="status">
            <span>文件：{{ fileName }}</span>
            <span v-if="sheet">工作表：{{ sheet }}</span>
          </div>
          <div class="io-file-actions">
            <a-button type="primary" @click="fileInput?.click()">
              {{ fileName ? '更换文件' : '选择文件' }}
            </a-button>
            <a-button :disabled="!fileName" @click="emit('validate')">校验预览</a-button>
          </div>
          <p v-if="fileName && !plan" class="io-hint">请先校验当前文件和导入设置。</p>
        </div>
      </div>
    </section>

    <section v-if="plan" class="io-card" aria-label="校验结果">
      <h4 class="io-title">
        <span class="io-step">3</span>
        校验结果
      </h4>
      <div class="io-stats">
        <div class="io-stat">
          <span class="io-stat-label">总行数</span>
          <span class="io-stat-value">{{ total }}</span>
        </div>
        <div class="io-stat">
          <span class="io-stat-label">可导入</span>
          <span class="io-stat-value io-stat-valid">{{ total - invalid }}</span>
        </div>
        <div class="io-stat">
          <span class="io-stat-label">错误</span>
          <span class="io-stat-value io-stat-invalid">{{ invalid }}</span>
        </div>
      </div>
      <div v-if="invalid" class="io-errors">
        <p v-for="row in invalidRows" :key="row.index">第 {{ row.index }} 行：{{ row.error }}</p>
      </div>
      <div v-if="strategy === 'per-row' && (invalid || total > 100)" class="io-file-actions">
        <a-checkbox v-if="invalid" v-model="skipInvalid">跳过错误行，只导入可导入的行</a-checkbox>
        <a-checkbox v-if="total > 100" v-model="background">后台导入（完成后通知）</a-checkbox>
      </div>
    </section>
  </div>
</template>
<style scoped src="./morePanels.css"></style>
<style scoped>
.io {
  font-family: 'Noto Sans SC', Inter, 'PingFang SC', 'Microsoft YaHei', sans-serif;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.io-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-2);
}
.io-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}
.io-step {
  display: inline-grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: rgb(var(--primary-6));
  color: var(--color-white);
  font-size: 12px;
  font-weight: 400;
}
.io-row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 8px;
}
.io-two {
  align-items: flex-start;
}
.io-two > * {
  min-width: 0;
}
.io-grow {
  flex: 1;
  min-width: 180px;
}
.io-narrow {
  width: 120px;
}
.io-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.io-label {
  font-size: 12px;
  color: var(--color-text-2);
}
.io-hint,
.io-hint-strong {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-3);
}
.io-hint-strong {
  font-size: 13px;
  color: var(--color-text-1);
}
.io-required {
  color: rgb(var(--red-6));
  font-weight: 600;
}
.io-template {
  box-sizing: border-box;
  flex: 0 1 250px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: flex-start;
  padding: 12px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-fill-1);
}
.io-drop {
  box-sizing: border-box;
  flex: 1 1 280px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-height: 100px;
  padding: 12px;
  border: 1px dashed var(--color-border-3);
  border-radius: 3px;
  text-align: center;
}
.io-drop:hover,
.io-drop:focus-within {
  border-color: rgb(var(--primary-6));
  background: var(--color-primary-light-1);
}
.io-file-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.io-drop .io-file-actions {
  justify-content: center;
}
.io-drop-title {
  font-size: 14px;
  color: var(--color-text-1);
}
.io-file-details {
  display: flex;
  flex-direction: column;
  max-width: 100%;
  font-size: 12px;
  color: var(--color-text-2);
  overflow-wrap: anywhere;
}
.io-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 8px;
}
.io-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px;
  border-radius: 3px;
  background: var(--color-fill-1);
}
.io-stat-valid {
  color: rgb(var(--green-6));
}
.io-stat-invalid {
  color: rgb(var(--red-6));
}
.io-stat-value {
  font-size: 20px;
  font-weight: 600;
}
.io-stat-label {
  font-size: 12px;
  color: var(--color-text-2);
}
.io-errors {
  max-height: 160px;
  overflow: auto;
  padding: 8px 12px;
  border-radius: 3px;
  background: rgb(var(--red-1));
  font-size: 13px;
  color: rgb(var(--red-6));
}
.io-errors p {
  margin: 0;
}
.io-errors p + p {
  margin-top: 4px;
}
@media (max-width: 640px) {
  .io-two > * {
    flex-basis: 100%;
  }
}
</style>
