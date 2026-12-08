<script setup lang="ts">
import { ref, useId } from 'vue'
import { api } from '../../api'

const props = defineProps<{ id: number }>()
type Rule = {
  disabled?: boolean
  timezone: string
  anchor_date?: string
  anchor_field?: string
  anchor_fields?: string[]
  anchor_pick?: string
  unit?: string
  before?: boolean
  offset?: number
  offset_field?: string
  period?: string
  event_key?: string
  template_ref?: number
  subject?: string
  condition?: string
  recipient?: string
  message?: string
  escalate_minutes?: number
  escalate_to?: string
  action_id?: number
}
type Draft = { id: number; version: string; code: string; definition: Rule }
const open = ref(false)
const busy = ref(false)
const error = ref('')
const rows = ref<Draft[]>([])
const draft = ref<Draft>()
const anchorMode = ref('field')
const offsetMode = ref('constant')
const anchorList = ref('')
type Receipt = {
  code: string
  version: number
  record: number
  due: string
  recipient: number
  kind: string
  status: string
  attempts: number
}
const receipts = ref<Receipt[]>()
const statusLabels: Record<string, string> = {
  sent: '已发送',
  executed: '已执行',
  cancelled: '已取消',
  failed: '执行失败',
  no_recipient: '无接收人',
}
const kindLabels: Record<string, string> = {
  remind: '提醒',
  escalate: '升级',
  action: '动作',
  submit: '提交',
  complete: '完成',
  unsubmit: '撤回',
  notify: '通知',
}
const offsetUnits: Record<string, string> = { days: '天', hours: '小时', minutes: '分钟' }
const scheduleLabels: Record<string, string> = {
  once: '一次',
  daily: '每天',
  weekly: '每周',
  monthly: '每月',
}
function triggerLabel(rule: Rule) {
  if (rule.event_key) return kindLabels[rule.event_key] ?? rule.event_key
  const anchor = rule.anchor_date || rule.anchor_field || rule.anchor_fields?.join('、')
  const period = scheduleLabels[rule.period ?? 'once'] ?? rule.period
  const unit = offsetUnits[rule.unit ?? 'days'] ?? rule.unit
  const offset = rule.offset_field || rule.offset
  const relative = offset ? `${rule.before ? '提前' : '延后'} ${offset} ${unit}` : ''
  return ['定时', anchor, period, relative].filter(Boolean).join(' · ')
}
function outcomeLabel(rule: Rule) {
  return [
    rule.template_ref
      ? `消息模板 #${rule.template_ref}`
      : rule.recipient && rule.message
        ? '内联提醒'
        : '',
    rule.action_id ? `受管动作 #${rule.action_id}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}
const templateList = useId()
const templates = ref<{ id: number; template_key: string; kind: string; isactive: string }[]>([])
async function loadTemplates() {
  try {
    const data = await api<{ templates: typeof templates.value }>('/b/notification-settings')
    templates.value = data.templates.filter((t) => t.kind === 'rule' && t.isactive === 'Y')
  } catch (e) {
    error.value = (e as Error).message
  }
}
const path = () => `/forms/${props.id}/time-rules`
async function readReceipts() {
  busy.value = true
  error.value = ''
  try {
    receipts.value = await api<Receipt[]>(path() + '?view=receipts')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function load() {
  receipts.value = undefined
  rows.value = await api<Draft[]>(path())
  draft.value = undefined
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
function edit(row?: Draft) {
  draft.value = row
    ? JSON.parse(JSON.stringify(row))
    : {
        id: 0,
        version: '',
        code: '',
        definition: { timezone: 'UTC', unit: 'days', period: 'once', before: true },
      }
  anchorMode.value = row?.definition.anchor_date
    ? 'date'
    : row?.definition.anchor_fields?.length
      ? 'fields'
      : 'field'
  anchorList.value = (row?.definition.anchor_fields ?? []).join(',')
  offsetMode.value = row?.definition.offset_field ? 'field' : 'constant'
}
async function save(method: 'PUT' | 'DELETE') {
  if (!draft.value) return
  busy.value = true
  error.value = ''
  const data = { ...draft.value, definition: { ...draft.value.definition } }
  const def = data.definition
  if (def.event_key) {
    for (const key of [
      'anchor_date',
      'anchor_field',
      'anchor_fields',
      'anchor_pick',
      'unit',
      'offset',
      'offset_field',
      'before',
      'period',
      'escalate_minutes',
      'escalate_to',
    ] as const)
      delete def[key]
  } else {
    delete def.event_key
    def.unit ??= 'days'
    def.period ??= 'once'
  }
  if (def.template_ref) {
    delete def.subject
    delete def.message
    delete def.recipient
  } else delete def.template_ref
  if (!def.event_key && anchorMode.value === 'fields') {
    def.anchor_fields = anchorList.value
      .split(',')
      .map((k) => k.trim())
      .filter(Boolean)
    def.anchor_pick ||= 'latest'
    delete def.anchor_field
    delete def.anchor_date
  } else {
    delete def.anchor_fields
    delete def.anchor_pick
    delete def[anchorMode.value === 'date' ? 'anchor_field' : 'anchor_date']
  }
  delete def[offsetMode.value === 'constant' ? 'offset_field' : 'offset']
  for (const key of ['action_id', 'escalate_minutes', 'offset'] as const) {
    if (!def[key]) delete def[key]
  }
  try {
    await api(path(), method, data)
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="提醒/定时规则">
    <button v-if="!open" type="button" @click="show">提醒/定时规则</button>
    <fieldset v-else :disabled="busy">
      <legend>提醒/定时规则</legend>
      <template v-if="receipts">
        <button type="button" @click="receipts = undefined">返回规则</button>
        <p v-if="!receipts.length">暂无可见回执</p>
        <table v-else>
          <caption>近期执行回执</caption>
          <thead>
            <tr>
              <th>规则 / 版本</th>
              <th>记录</th>
              <th>到期点</th>
              <th>类型</th>
              <th>接收人</th>
              <th>状态</th>
              <th>次数</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in receipts" :key="[r.version, r.record, r.kind, r.due].join('/')">
              <td>{{ r.code }} / {{ r.version }}</td>
              <td>{{ r.record }}</td>
              <td>{{ new Date(r.due).toLocaleString() }}</td>
              <td>{{ kindLabels[r.kind.split(':')[0]!] ?? r.kind }}</td>
              <td>{{ r.recipient || '—' }}</td>
              <td>{{ statusLabels[r.status] }}</td>
              <td>{{ r.attempts }}</td>
            </tr>
          </tbody>
        </table>
      </template>
      <template v-else-if="!draft">
        <button type="button" @click="readReceipts">查看回执</button>
        <ul v-if="rows.length">
          <li v-for="row in rows" :key="row.id">
            <button type="button" @click="edit(row)">{{ row.code }}</button>
            <span>
              {{ triggerLabel(row.definition) }}
              <template v-if="outcomeLabel(row.definition)">
                · {{ outcomeLabel(row.definition) }}
              </template>
            </span>
            <span v-if="row.definition.disabled">· 停用</span>
            <div v-if="row.definition.condition">条件：{{ row.definition.condition }}</div>
          </li>
        </ul>
        <p v-else-if="!error">暂无规则</p>
        <button type="button" @click="edit()">新增规则</button>
      </template>
      <template v-else>
        <label>
          规则编码
          <input v-model="draft.code" />
        </label>
        <label>
          <input v-model="draft.definition.disabled" type="checkbox" />
          停用此规则
        </label>
        <label>
          时区
          <input v-model="draft.definition.timezone" placeholder="Asia/Shanghai" />
        </label>
        <template v-if="!draft.definition.event_key">
          <label>
            锚点
            <select v-model="anchorMode">
              <option value="field">日期字段</option>
              <option value="fields">多个日期字段取较晚/较早者</option>
              <option value="date">固定日期</option>
            </select>
          </label>
          <label v-if="anchorMode === 'field'">
            锚点字段
            <input v-model="draft.definition.anchor_field" />
          </label>
          <template v-else-if="anchorMode === 'fields'">
            <label>
              锚点字段（2–5 个，逗号分隔）
              <input v-model="anchorList" placeholder="assigned_at,last_followed_at,creationdate" />
            </label>
            <label>
              取值
              <select v-model="draft.definition.anchor_pick">
                <option value="latest">较晚者</option>
                <option value="earliest">较早者</option>
              </select>
            </label>
          </template>
          <label v-else>
            锚点日期
            <input v-model="draft.definition.anchor_date" type="date" />
          </label>
          <label>
            偏移来源
            <select v-model="offsetMode">
              <option value="constant">常数</option>
              <option value="field">数值字段</option>
            </select>
          </label>
          <label v-if="offsetMode === 'constant'">
            偏移量
            <input v-model.number="draft.definition.offset" type="number" min="0" />
          </label>
          <label v-else>
            偏移字段
            <input
              v-model="draft.definition.offset_field"
              placeholder="本表数值字段，或 team_id.rule_id.idle_days"
            />
          </label>
          <label>
            偏移单位
            <select v-model="draft.definition.unit">
              <option value="days">天</option>
              <option value="hours">小时</option>
              <option value="minutes">分钟</option>
            </select>
          </label>
          <label>
            <input v-model="draft.definition.before" type="checkbox" />
            提前（取消勾选为延后）
          </label>
          <label>
            周期
            <select v-model="draft.definition.period">
              <option value="once">一次</option>
              <option value="daily">每天</option>
              <option value="weekly">每周</option>
              <option value="monthly">每月</option>
            </select>
          </label>
        </template>
        <label>
          触发方式
          <select v-model="draft.definition.event_key">
            <option :value="undefined">定时</option>
            <option value="submit">提交</option>
            <option value="complete">完成</option>
            <option value="unsubmit">撤回</option>
            <option value="notify">通知</option>
          </select>
        </label>
        <label>
          受管模板 ID
          <input
            v-model.number="draft.definition.template_ref"
            type="number"
            min="1"
            :list="templateList"
            placeholder="留空时填写下方提醒内容"
            @focus="loadTemplates"
          />
        </label>
        <datalist :id="templateList">
          <option v-for="t in templates" :key="t.id" :value="t.id">{{ t.template_key }}</option>
        </datalist>
        <label>
          触发条件
          <input
            v-model="draft.definition.condition"
            placeholder="表达式，可使用 state.value 或 workflow.status"
          />
        </label>
        <template v-if="!draft.definition.template_ref">
          <label>
            消息主题
            <input v-model="draft.definition.subject" />
          </label>
          <label>
            接收人字段或引用路径
            <input
              v-model="draft.definition.recipient"
              placeholder="ownerid 或 team_id.manager_id"
            />
          </label>
          <label>
            消息正文
            <textarea
              v-model="draft.definition.message"
              placeholder="可使用 {record}、{due}、{rule}"
            />
          </label>
        </template>
        <label v-if="!draft.definition.event_key">
          锚点后升级间隔（分钟）
          <input v-model.number="draft.definition.escalate_minutes" type="number" min="0" />
        </label>
        <label v-if="!draft.definition.event_key">
          升级接收人字段或引用路径
          <input v-model="draft.definition.escalate_to" />
        </label>
        <label>
          受管动作 ID
          <input v-model.number="draft.definition.action_id" type="number" min="1" />
        </label>
        <button type="button" class="config-primary" @click="save('PUT')">保存草稿</button>
        <button v-if="draft.id" type="button" @click="save('DELETE')">删除草稿</button>
        <button type="button" @click="draft = undefined">取消</button>
      </template>
      <p v-if="error" role="alert">
        {{ error }}
        <button type="button" @click="show">重新读取</button>
      </p>
    </fieldset>
  </section>
</template>
