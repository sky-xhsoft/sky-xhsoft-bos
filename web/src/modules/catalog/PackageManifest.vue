<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { api } from '../../api'

interface Entry {
  key: string
  type: string
  phase: string
  source_version: number
  conflict: string
  values?: Record<string, string>
  refs?: Record<string, string>
  depends?: string[]
  enum_key?: string
  file?: { name: string; content: string; sha256: string }
}
interface Manifest {
  key: string
  version: number
  items: Entry[]
}
interface Version {
  key: string
  version: number
  published: boolean
}
const emit = defineEmits<{ changed: [] }>()
interface Kind {
  phase: string
  columns: string[]
  required: string[]
  links: Record<string, string> | null
  capture: boolean
}
const kinds = ref<Record<string, Kind>>({})
const versions = ref<Version[]>([])
const manifest = ref<Manifest>({ key: '', version: 1, items: [] })
interface Archive {
  format: string
  content: string
  sha256: string
}
const openedFile = ref<{ archive: Archive; original: string }>()
const selected = ref(-1)
const entry = ref<Entry>(emptyEntry())
const values = ref('{}')
const attrs = ref<Record<string, string>>({})
const links = ref<Record<string, string>>({})
const dependencies = ref('')
const source = ref<number>()
const sources = ref<Record<string, number>>({})
const bindings = ref<Record<string, number>>({})
const feedback = ref('')
const details = ref<HTMLDetailsElement>()
const busy = ref(false)
const refreshPublished = () => {
  if (details.value?.open)
    void list().catch((e) => {
      feedback.value = (e as Error).message
    })
}
onMounted(() => window.addEventListener('xhsky-meta-published', refreshPublished))
onUnmounted(() => window.removeEventListener('xhsky-meta-published', refreshPublished))
const editing = ref(false)
function emptyEntry(): Entry {
  return { key: '', type: 'form', phase: 'define', source_version: 1, conflict: 'preserve' }
}
async function loadPanel() {
  if (!Object.keys(kinds.value).length)
    kinds.value = await api<Record<string, Kind>>('/b/packages?types=1')
  await list()
}
function changeType() {
  attrs.value = {}
  links.value = {}
  source.value = undefined
  values.value = '{}'
  delete entry.value.file
  delete entry.value.enum_key
}
function nonempty(values: Record<string, string>) {
  return Object.fromEntries(Object.entries(values).filter(([, v]) => v !== ''))
}
async function run(action: () => Promise<void>) {
  if (busy.value) return
  feedback.value = ''
  busy.value = true
  try {
    await action()
  } catch (e) {
    feedback.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function list() {
  versions.value = await api<Version[]>('/b/packages')
}
function removeEntry(index: number) {
  const [item] = manifest.value.items.splice(index, 1)
  delete sources.value[item.key]
  delete bindings.value[item.key]
  editing.value = false
}
function edit(index: number) {
  selected.value = index
  const item = manifest.value.items[index] ?? {
    ...emptyEntry(),
    source_version: manifest.value.version,
  }
  entry.value = { ...item }
  values.value = JSON.stringify(item.values ?? {}, null, 2)
  attrs.value = { ...item.values }
  links.value = { ...item.refs }
  dependencies.value = item.depends?.join(', ') ?? ''
  source.value = sources.value[item.key]
  editing.value = true
}
function saveEntry() {
  try {
    const item = {
      ...entry.value,
      key: entry.value.key.trim(),
      phase: kinds.value[entry.value.type].phase,
      values: entry.value.type === 'seed' ? JSON.parse(values.value) : nonempty(attrs.value),
      refs: nonempty(links.value),
      depends: dependencies.value
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
    }
    if (
      !item.key ||
      manifest.value.items.some((v, i) => i !== selected.value && v.key === item.key)
    )
      throw Error('请输入唯一的条目稳定键')
    const old = manifest.value.items[selected.value]?.key
    if (old) delete sources.value[old]
    if (source.value) sources.value[item.key] = source.value
    if (selected.value < 0) manifest.value.items.push(item)
    else manifest.value.items[selected.value] = item
    editing.value = false
    feedback.value = ''
  } catch (e) {
    feedback.value = (e as Error).message
  }
}
function replace(doc: Manifest) {
  if (
    typeof doc?.key !== 'string' ||
    !Number.isInteger(doc.version) ||
    !Array.isArray(doc.items) ||
    doc.items.some((i) => !i || typeof i.key !== 'string' || !kinds.value[i.type])
  )
    throw Error('示例包格式无效')
  manifest.value = doc
  openedFile.value = undefined
  sources.value = {}
  bindings.value = {}
  editing.value = false
}
function path(v: Version) {
  return '/b/packages?key=' + encodeURIComponent(v.key) + '&version=' + v.version
}
async function open(v: Version) {
  replace(await api<Manifest>(path(v)))
}
async function download(v: Version) {
  const doc = await api(path(v) + '&published=1&download=1')
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' }),
  )
  const link = document.createElement('a')
  link.href = url
  link.download = v.key + '-v' + v.version + '.json'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
async function readFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (file)
    await run(async () => {
      if (file.size > 32 * 1024 * 1024) throw Error('文件超过 32 MiB')
      const bundle = JSON.parse(await file.text())
      if (bundle.format !== 'xhsky-package-v1' || typeof bundle.content !== 'string')
        throw Error('请选择从已发布清单下载的示例包')
      const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(bundle.content))
      const digest = Array.from(new Uint8Array(hash), (n) => n.toString(16).padStart(2, '0')).join(
        '',
      )
      if (digest !== bundle.sha256) throw Error('包文件 SHA-256 校验失败')
      replace(JSON.parse(bundle.content))
      openedFile.value = { archive: bundle, original: JSON.stringify(manifest.value) }
    })
  input.value = ''
}
async function save() {
  await api('/b/packages/save', 'POST', { manifest: manifest.value })
  await list()
  emit('changed')
  feedback.value = '草稿已保存。校验并重新装载后可以下载此版本。'
}
async function capture() {
  manifest.value = await api<Manifest>('/b/packages/capture', 'POST', {
    manifest: manifest.value,
    sources: sources.value,
  })
  feedback.value = '已从所选配置读取属性、引用和模板附件。'
}
async function install() {
  const file = openedFile.value
  const payload =
    file && file.original === JSON.stringify(manifest.value)
      ? { archive: file.archive }
      : { manifest: manifest.value }
  const result = await api<{ installed: boolean }>('/b/packages/install', 'POST', {
    ...payload,
    bindings: bindings.value,
  })
  feedback.value = result.installed ? '安装成功' : '此版本已安装'
  if (result.installed) {
    emit('changed')
    window.dispatchEvent(new Event('xhsky-meta-published'))
  }
}
</script>

<template>
  <details
    ref="details"
    class="package-manifest"
    @toggle="($event.target as HTMLDetailsElement).open && run(loadPanel)"
  >
    <summary>示例包清单</summary>
    <fieldset :disabled="busy">
      <legend>包版本</legend>
      <ul v-if="versions.length">
        <li v-for="v in versions" :key="v.key + v.version">
          {{ v.key }} v{{ v.version }} · {{ v.published ? '已发布' : '草稿' }}
          <button @click="run(() => open(v))">打开</button>
          <button v-if="v.published" @click="run(() => download(v))">下载</button>
        </li>
      </ul>
      <label>
        从文件打开
        <input type="file" accept=".json,application/json" @change="readFile" />
      </label>
      <label>
        包稳定键
        <input v-model="manifest.key" placeholder="example.forms" />
      </label>
      <label>
        版本
        <input v-model.number="manifest.version" type="number" min="1" />
      </label>
      <ul>
        <li v-for="(item, i) in manifest.items" :key="item.key">
          {{ item.key }} · {{ item.type }}
          <button @click="edit(i)">编辑</button>
          <button @click="removeEntry(i)">移除条目</button>
          <label v-if="['group', 'user'].includes(item.type)">
            目标租户{{ item.type === 'group' ? '组' : '用户' }} ID
            <input v-model.number="bindings[item.key]" type="number" min="1" />
          </label>
        </li>
      </ul>
      <button @click="edit(-1)">添加条目</button>
      <fieldset v-if="editing">
        <legend>条目配置</legend>
        <label>
          类型
          <select v-model="entry.type" @change="changeType">
            <option v-for="kind in Object.keys(kinds)" :key="kind">{{ kind }}</option>
          </select>
        </label>
        <label>
          稳定键
          <input v-model="entry.key" />
        </label>
        <label v-if="entry.type === 'form'">
          枚举编码字段（供初值使用）
          <input v-model="entry.enum_key" />
        </label>
        <label>
          来源版本
          <input v-model.number="entry.source_version" type="number" min="1" />
        </label>
        <label>
          导入阶段
          <output>{{ kinds[entry.type]?.phase }}</output>
        </label>
        <label>
          冲突策略
          <select v-model="entry.conflict">
            <option value="preserve">保留本地修改</option>
            <option value="fail">停止安装</option>
          </select>
        </label>
        <label>
          依赖键（逗号分隔）
          <input v-model="dependencies" />
        </label>
        <label v-if="entry.type === 'seed'">
          枚举初值（字段名与字符串值的 JSON 对象）
          <textarea v-model="values" rows="4" />
        </label>
        <div v-else class="package-fields">
          <label v-for="col in kinds[entry.type]?.columns" :key="col">
            {{ col }}{{ kinds[entry.type].required.includes(col) ? '（必填）' : '' }}
            <input v-model="attrs[col]" />
          </label>
        </div>
        <div class="package-fields">
          <label v-for="(target, col) in kinds[entry.type]?.links" :key="col">
            {{ col }} → {{ target }} 稳定键
            <input v-model="links[col]" list="package-item-keys" />
          </label>
        </div>
        <datalist id="package-item-keys">
          <option v-for="item in manifest.items" :key="item.key" :value="item.key" />
        </datalist>
        <label v-if="kinds[entry.type]?.capture">
          读取已发布配置的本地记录 ID
          <input v-model.number="source" type="number" min="1" />
        </label>
        <span v-if="entry.file">{{ entry.file.name }} · SHA-256 {{ entry.file.sha256 }}</span>
        <button @click="saveEntry">应用条目</button>
        <button @click="editing = false">取消编辑</button>
      </fieldset>
      <fieldset :disabled="editing">
        <legend>清单操作</legend>
        <button v-if="Object.keys(sources).length" @click="run(capture)">读取已选配置</button>
        <button @click="run(save)">保存清单草稿</button>
        <button @click="run(install)">安装到当前租户并发布</button>
      </fieldset>
    </fieldset>
    <p v-if="feedback" role="status">{{ feedback }}</p>
  </details>
</template>

<style scoped>
.package-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 0 10px;
}
.package-fields input {
  display: block;
  width: 100%;
  box-sizing: border-box;
}
.package-manifest fieldset {
  margin: 8px 0;
  border: 1px solid var(--color-border);
  padding: 10px;
}
.package-manifest label {
  display: block;
  margin: 6px 0;
}
.package-manifest textarea {
  display: block;
  width: 100%;
  box-sizing: border-box;
}
.package-manifest button {
  margin: 2px 4px 2px 0;
}
</style>
