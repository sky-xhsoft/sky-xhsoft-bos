<script setup lang="ts">
import { computed, nextTick, ref, toRefs } from 'vue'
import type { ExportState } from './useMoreExport'

const props = defineProps<{ state: ExportState }>()
const emit = defineEmits<{ openDirectory: [] }>()
const { filename, format, separator } = toRefs(props.state)
const types = [
  { value: 'xls', label: 'Excel 97-2003' },
  { value: 'xlsx', label: 'Excel' },
  { value: 'csv', label: 'CSV' },
  { value: 'txt', label: '文本' },
]
const customSeparator = ref(false)
const separatorMode = computed({
  get: () =>
    customSeparator.value
      ? 'custom'
      : separator.value === ','
        ? 'comma'
        : separator.value === '\t'
          ? 'tab'
          : 'custom',
  set: (mode) => {
    customSeparator.value = mode === 'custom'
    separator.value = mode === 'comma' ? ',' : mode === 'tab' ? '\t' : ''
  },
})
function selectPreset(event: Event) {
  customSeparator.value = false
  props.state.applyPreset((event.target as HTMLSelectElement).value)
}
async function deletePreset() {
  await props.state.deletePreset()
  if (!props.state.presetId) customSeparator.value = false
}
const savingAs = ref(false)
const presetName = ref('')
const presetInput = ref<HTMLInputElement>()
async function startSaving() {
  savingAs.value = true
  await nextTick()
  presetInput.value?.focus()
}
async function save() {
  if (presetName.value.trim() && (await props.state.savePreset(presetName.value.trim()))) {
    savingAs.value = false
    presetName.value = ''
  }
}
const fields = computed(() => new Map(props.state.items.map((f) => [f.key, f])))
const blocked = computed(() => props.state.items.filter((f) => !f.export || f.key === 'id'))
const available = computed(() =>
  props.state.items.filter(
    (f) => f.export && f.key !== 'id' && !props.state.displayed.includes(f.key),
  ),
)
const numbers = computed(() => new Map(props.state.columns.map((key, i) => [key, i + 1])))
const adding = ref(false)
const search = ref('')
const searchInput = ref<HTMLInputElement>()
const matches = computed(() => {
  const term = search.value.trim().toLowerCase()
  return available.value.filter((f) => (f.key + ' ' + f.label).toLowerCase().includes(term))
})
async function toggleSearch() {
  adding.value = !adding.value
  search.value = ''
  if (adding.value) {
    await nextTick()
    searchInput.value?.focus()
  }
}
function add(key: string) {
  props.state.add(key)
  adding.value = false
  search.value = ''
}
const dragging = ref('')
function drag(key: string, event: DragEvent) {
  dragging.value = key
  event.dataTransfer?.setData('text/plain', key)
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}
function drop(target: string) {
  props.state.move(dragging.value, target)
  dragging.value = ''
}
function step(key: string, delta: number) {
  const target = props.state.displayed[props.state.displayed.indexOf(key) + delta]
  if (target) props.state.move(key, target)
}
</script>

<template>
  <div class="export-panel">
    <div class="settings">
      <section class="card file" aria-label="文件">
        <label for="export-filename">文件名</label>
        <div class="line">
          <input id="export-filename" v-model="filename" maxlength="200" />
          <span class="muted">.{{ format }}</span>
        </div>
        <span>文件类型</span>
        <div class="types" role="group" aria-label="文件类型">
          <button
            v-for="t in types"
            :key="t.value"
            type="button"
            :aria-pressed="format === t.value"
            @click="format = t.value"
          >
            {{ t.label }}
            <small>.{{ t.value }}</small>
          </button>
        </div>
        <label for="export-separator">分隔符</label>
        <div class="line">
          <select v-if="format === 'txt'" id="export-separator" v-model="separatorMode">
            <option value="comma">逗号（,）</option>
            <option value="tab">制表符 Tab</option>
            <option value="custom">自定义</option>
          </select>
          <input
            v-else
            id="export-separator"
            disabled
            placeholder="仅文本文件需要：逗号，｜ 制表符 Tab ｜ 自定义"
          />
          <input
            v-if="format === 'txt' && separatorMode === 'custom'"
            v-model="separator"
            maxlength="10"
            aria-label="自定义分隔符"
            placeholder="输入分隔符"
          />
          <button type="button" class="link" @click="emit('openDirectory')">查看导出目录</button>
        </div>
      </section>
      <section class="card" aria-label="导出方案">
        <h3>导出方案</h3>
        <div class="line presets">
          <select aria-label="导出方案" :value="state.presetId" @change="selectPreset">
            <option value="">当前列表字段（默认）</option>
            <option v-for="p in state.presets" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
          <button
            type="button"
            class="link"
            :disabled="state.loadingPresets || !state.canSavePreset"
            @click="startSaving"
          >
            另存为方案…
          </button>
          <button
            type="button"
            class="link danger"
            :disabled="!state.presetId"
            @click="deletePreset"
          >
            删除方案
          </button>
        </div>
        <form v-if="savingAs" class="line" @submit.prevent="save">
          <input
            ref="presetInput"
            v-model="presetName"
            maxlength="60"
            aria-label="方案名称"
            placeholder="方案名称"
          />
          <button :disabled="!presetName.trim() || !state.canSavePreset">保存</button>
          <button type="button" @click="savingAs = false">取消</button>
        </form>
        <p v-if="state.presetError" role="alert">{{ state.presetError }}</p>
        <p>方案保存右侧的字段与顺序、文件类型和分隔符；默认方案始终取当前列表布局的字段。</p>
      </section>
      <section class="card" aria-label="导出预览">
        <header>
          <h3>导出预览</h3>
          <small v-if="state.sample">
            前 {{ state.sample.rows.length }} 行 · 共 {{ state.sample.total }} 行 ·
            随右侧字段与顺序实时变化
          </small>
        </header>
        <p v-if="state.sampleError" role="alert">{{ state.sampleError }}</p>
        <p v-else-if="!state.columns.length">请开启要预览的字段。</p>
        <p v-else-if="!state.sample" role="status">正在读取预览…</p>
        <p v-else-if="!state.sample.rows.length">当前条件下没有可导出的记录。</p>
        <div v-else class="preview">
          <table>
            <thead>
              <tr>
                <th v-for="key in state.columns" :key="key" scope="col">
                  {{ fields.get(key)?.label }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, index) in state.sample.rows" :key="index">
                <td v-for="key in state.columns" :key="key" :title="row[key]">
                  {{ row[key] || '—' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <p class="scope-note">
        导出的是查询结果的全部记录，不含主键。文本文件可选逗号、制表符（Tab）或自定义分隔符；XLSX
        中长整数、高精度小数与带前导零的文本按文本保存。
      </p>
    </div>
    <section class="card fields" aria-label="导出字段">
      <header>
        <h3>导出字段</h3>
        <span class="count">导出 {{ state.columns.length }} / {{ state.displayed.length }}</span>
        <button class="link restore" type="button" @click="state.restoreFields">
          恢复为列表字段
        </button>
      </header>
      <p>
        默认取当前列表{{
          state.layout?.name ? '「' + state.layout.name + '」' : ''
        }}的列，按列顺序导出。点击行尾开关启用 / 关闭字段，关闭的字段保留在原位置。拖动 ⠿ 调整顺序。
      </p>
      <ol aria-label="导出字段列表">
        <li
          v-for="key in state.displayed"
          :key="key"
          :class="{ off: !numbers.has(key) }"
          @dragover.prevent
          @drop.prevent="drop(key)"
        >
          <button
            class="handle"
            type="button"
            draggable="true"
            :aria-label="'调整' + fields.get(key)?.label + '顺序'"
            title="拖动或用上下方向键排序"
            @dragstart="drag(key, $event)"
            @dragend="dragging = ''"
            @keydown.up.prevent="step(key, -1)"
            @keydown.down.prevent="step(key, 1)"
          >
            ⠿
          </button>
          <b>{{ numbers.get(key) ?? '–' }}</b>
          <span>{{ fields.get(key)?.label }}</span>
          <small>{{ key }}</small>
          <small v-if="!numbers.has(key)">已关闭</small>
          <button
            type="button"
            role="switch"
            :aria-label="fields.get(key)?.label"
            :aria-checked="numbers.has(key)"
            class="switch"
            @click="state.toggle(key)"
          ></button>
        </li>
      </ol>
      <button
        class="add"
        type="button"
        :disabled="!available.length"
        :aria-expanded="adding"
        @click="toggleSearch"
      >
        + 添加字段
        <small>从其他 {{ available.length }} 个可导出字段中选择（可搜索）</small>
      </button>
      <div v-if="adding" class="picker">
        <input
          ref="searchInput"
          v-model="search"
          aria-label="搜索导出字段"
          placeholder="搜索字段名称或字段键"
          @keydown.esc="adding = false"
        />
        <div class="choices">
          <button v-for="f in matches" :key="f.key" type="button" @click="add(f.key)">
            {{ f.label }}
            <small>{{ f.key }}</small>
          </button>
          <p v-if="!matches.length">没有匹配字段</p>
        </div>
      </div>
      <div v-if="blocked.length" class="blocked">
        <strong>不可导出（{{ blocked.length }}）</strong>
        <div v-for="f in blocked" :key="f.key">
          {{ f.label }}
          <span>{{ f.key }}</span>
          {{ f.export_blocked }}
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.export-panel {
  --accent: rgb(var(--primary-6));
  display: grid;
  grid-template-columns: minmax(0, 1.77fr) minmax(0, 1fr);
  align-items: start;
  gap: 12px;
  color: var(--color-text-1);
  font-size: 13px;
}
.settings,
.file,
.fields,
.picker {
  display: grid;
  gap: 8px;
  min-width: 0;
}
.settings {
  gap: 10px;
}
.card {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--color-border-2);
  border-radius: 4px;
  background: var(--color-bg-2);
}
header,
.line {
  display: flex;
  align-items: center;
  gap: 8px;
}
h3 {
  font-size: 14px;
  line-height: 20px;
  margin: 0;
}
.line + .line,
h3 + .line,
header + .preview,
.card > p {
  margin-top: 6px;
}
p,
small,
.muted {
  margin: 0;
  color: var(--color-text-3);
  font-size: 12px;
  line-height: 1.45;
}
input,
select,
button {
  font: inherit;
  color: inherit;
}
input,
select,
.types button,
form button {
  box-sizing: border-box;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-2);
}
input,
select {
  height: 28px;
  padding: 0 8px;
  min-width: 0;
}
.line > input,
.line > select {
  flex: 1;
}
input:disabled {
  background: var(--color-fill-1);
}
input:disabled::placeholder {
  color: var(--color-text-4);
}
button {
  cursor: pointer;
}
button:disabled {
  cursor: default;
  opacity: 0.55;
}
.types {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 120px));
  gap: 8px;
}
.types button {
  padding: 8px 12px;
  min-height: 54px;
  text-align: left;
}
.types small {
  display: block;
}
.types button[aria-pressed='true'] {
  border-color: var(--accent);
  background: rgb(var(--primary-1));
  color: var(--accent);
}
.types button[aria-pressed='true'] small {
  color: inherit;
}
.link,
.handle {
  background: transparent;
  border: 0;
  padding: 0;
  color: var(--accent);
  white-space: nowrap;
}
.danger {
  color: rgb(var(--danger-6));
}
.presets select {
  flex: 0 1 240px;
}
.scope-note {
  line-height: 1.6;
}
.preview {
  overflow-x: auto;
  border: 1px solid var(--color-border-2);
}
table {
  border-collapse: collapse;
  white-space: nowrap;
  width: 100%;
  font-size: 12px;
}
th,
td {
  height: 24px;
  padding: 0 8px;
  text-align: left;
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
}
th {
  font-weight: normal;
  color: var(--color-text-3);
  background: var(--color-fill-1);
}
td {
  border-top: 1px solid var(--color-border-2);
}
.fields p {
  margin: 0;
}
.count {
  border-radius: 12px;
  padding: 1px 8px;
  background: var(--color-fill-2);
  font-size: 12px;
}
.restore,
.switch {
  margin-left: auto;
}
ol {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 4px;
  max-height: 325px;
  overflow-y: auto;
}
li {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 32px;
  padding: 0 9px;
  border: 1px solid var(--color-border-2);
  border-radius: 4px;
}
li b {
  color: var(--accent);
  font-size: 12px;
}
li small {
  overflow: hidden;
  text-overflow: ellipsis;
}
li.off {
  color: var(--color-text-3);
  background: var(--color-fill-1);
}
li.off b {
  color: inherit;
}
.handle {
  cursor: grab;
  color: var(--color-text-3);
}
.switch {
  flex: none;
  position: relative;
  border: 0;
  width: 32px;
  height: 18px;
  border-radius: 12px;
  background: var(--color-fill-4);
}
.switch::after {
  content: '';
  position: absolute;
  left: 2px;
  top: 2px;
  width: 14px;
  height: 14px;
  background: white;
  border-radius: 50%;
}
.switch[aria-checked='true'] {
  background: var(--accent);
}
.switch[aria-checked='true']::after {
  left: 16px;
}
.add {
  text-align: left;
  padding: 5px 8px;
  background: transparent;
  border: 1px dashed var(--color-border-2);
  border-radius: 3px;
  color: var(--accent);
}
.choices,
.blocked {
  overflow-y: auto;
  max-height: 120px;
}
.choices button {
  display: block;
  width: 100%;
  text-align: left;
  border: 0;
  background: transparent;
  padding: 5px;
}
.choices button:hover {
  background: var(--color-fill-2);
}
.blocked {
  background: var(--color-fill-2);
  border-radius: 4px;
  color: var(--color-text-3);
  padding: 7px 8px;
  font-size: 12px;
  line-height: 1.55;
}
@media (max-width: 800px) {
  .export-panel {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
