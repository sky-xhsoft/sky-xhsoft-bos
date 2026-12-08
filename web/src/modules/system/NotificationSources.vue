<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../api'

type Source = {
  id: number
  source_key: string
  provider_key: string
  category_key: string
  label: string
  empty_text: string
  order_no: number
  template_ref: number
  isactive: string
  version: string
}
type EventText = { subject: string; body: string }
type Template = {
  events: Record<string, EventText>
  id: number
  template_key: string
  kind: string
  subject: string
  body: string
  recipient: string
  channel: string
  isactive: string
  version: string
}
const allowed = ref(false)
const open = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const sources = ref<Source[]>([])
const events = ref<Record<string, string>>({})
const templates = ref<Template[]>([])
const path = '/b/notification-settings'
onMounted(async () => {
  try {
    allowed.value =
      (await api<Record<string, boolean>>('/b/capabilities'))['metadata.publish'] === true
  } catch {
    allowed.value = false
  }
})
async function load() {
  const data = await api<{
    sources: Source[]
    templates: Template[]
    events: Record<string, string>
  }>(path)
  events.value = data.events
  sources.value = data.sources
  templates.value = data.templates
}
async function show() {
  open.value = true
  busy.value = true
  error.value = ''
  try {
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function save(kind: 'sources' | 'templates', row: Source | Template) {
  busy.value = true
  error.value = notice.value = ''
  try {
    await api(path + '/' + kind, 'PUT', row)
    const data = await api<{
      sources: Source[]
      templates: Template[]
      events: Record<string, string>
    }>(path)
    const saved =
      kind === 'sources'
        ? data.sources.find((s) => s.id === row.id)
        : data.templates.find((t) => t.template_key === (row as Template).template_key)
    if (saved) Object.assign(row, saved)
    notice.value = '草稿已保存，发布系统结构后生效'
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function addEvent(t: Template, e: Event) {
  const select = e.target as HTMLSelectElement
  if (select.value) t.events[select.value] = { subject: t.subject, body: t.body }
  select.value = ''
}
function addTemplate() {
  templates.value.push({
    events: {},
    id: 0,
    template_key: '',
    kind: 'rule',
    subject: '',
    body: '',
    recipient: '',
    channel: 'local-recording',
    isactive: 'Y',
    version: '',
  })
}
</script>
<template>
  <section v-if="allowed">
    <button type="button" @click="show">通知来源</button>
    <fieldset v-if="open" :disabled="busy">
      <legend>通知来源</legend>
      <div v-for="s in sources" :key="s.id">
        <strong>{{ s.source_key }}</strong>
        <label>
          分类键
          <input v-model="s.category_key" />
        </label>
        <label>
          显示名称
          <input v-model="s.label" />
        </label>
        <label>
          空状态文字
          <input v-model="s.empty_text" />
        </label>
        <label>
          顺序
          <input v-model.number="s.order_no" type="number" />
        </label>
        <label>
          显示模板
          <select v-model="s.template_ref">
            <option
              v-for="t in templates.filter((t) => t.kind === 'feed' && t.id)"
              :key="t.id"
              :value="t.id"
            >
              {{ t.template_key }}
            </option>
          </select>
        </label>
        <label>
          <input v-model="s.isactive" type="checkbox" true-value="Y" false-value="N" />
          启用
        </label>
        <button type="button" @click="save('sources', s)">保存来源</button>
      </div>
      <h4>通知模板</h4>
      <div v-for="(t, i) in templates" :key="i">
        <label>
          模板键
          <input v-model="t.template_key" :disabled="!!t.id" />
        </label>
        <span v-if="t.id">ID {{ t.id }}</span>
        <select v-model="t.kind" aria-label="模板类型" :disabled="!!t.id">
          <option value="rule">表单提醒</option>
          <option value="feed">通知来源</option>
        </select>
        <label>
          主题
          <input v-model="t.subject" />
        </label>
        <label>
          正文
          <textarea v-model="t.body" />
        </label>
        <template v-if="t.kind === 'feed'">
          <label>
            事件模板
            <select @change="addEvent(t, $event)">
              <option value="">选择事件</option>
              <option
                v-for="event in Object.keys(events).filter((k) => !(k in t.events))"
                :key="event"
                :value="event"
              >
                {{ events[event] }} · {{ event }}
              </option>
            </select>
          </label>
          <div v-for="(text, event) in t.events" :key="event">
            <span>{{ event }}</span>
            <label>
              事件主题
              <input v-model="text.subject" />
            </label>
            <label>
              事件正文
              <textarea v-model="text.body" />
            </label>
            <button type="button" @click="delete t.events[event]">使用默认模板</button>
          </div>
        </template>
        <label v-if="t.kind === 'rule'">
          收件人路径
          <input v-model="t.recipient" placeholder="ownerid" />
        </label>
        <small>
          {{
            t.kind === 'feed'
              ? '可用字段 {title}、{summary}、{actor}'
              : '站内发送，可用字段 {record}、{due}、{rule}'
          }}
        </small>
        <label>
          <input v-model="t.isactive" type="checkbox" true-value="Y" false-value="N" />
          启用
        </label>
        <button type="button" @click="save('templates', t)">保存模板</button>
      </div>
      <button type="button" @click="addTemplate">新增模板</button>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="notice" role="status">{{ notice }}</p>
    </fieldset>
  </section>
</template>
