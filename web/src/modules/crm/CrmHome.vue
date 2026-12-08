<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, type MenuItem, type Row, type User } from '../../api'
import { useLatestRequest } from '../../composables/useLatestRequest'
import DataPage from '../../views/DataPage.vue'
import CrmList from './CrmList.vue'
import LayoutDrawer from './LayoutDrawer.vue'
import { effective, title, type PortalLayout, type Widget } from './layout'
import { periods, type CrmRecord, type Drill, type Period } from './data'
import { portalCards, type Card, type Line } from './portal'
import './crm.css'

const scope = ref('mine'),
  period = ref<Period>('month')
const layout = ref<PortalLayout>(),
  portal = ref<number>(),
  drawer = ref(false)
const actor = ref(0),
  menu = ref<MenuItem[]>([]),
  refresh = ref(0)
const error = ref(''),
  layoutError = ref('')
const widgets = computed(() => effective(layout.value).filter((w) => w.visible))
const cards = ref<Partial<Record<Widget, Card>>>({}),
  errors = ref<Partial<Record<Widget, string>>>({})
const drill = ref<Drill>(),
  record = ref<CrmRecord>()
const reads = useLatestRequest(),
  session = useLatestRequest()
async function initialize() {
  const signal = session.start()
  reads.cancel()
  actor.value = 0
  layout.value = undefined
  portal.value = undefined
  error.value = ''
  layoutError.value = ''
  let userID = 0
  try {
    const [user, items] = await Promise.all([
      api<User>('/me', 'GET', undefined, { signal }),
      api<MenuItem[]>('/menu', 'GET', undefined, { signal }),
    ])
    if (signal.aborted) return
    userID = user.id
    menu.value = items
    const name = 'CRM 我的待办'
    const query = new URLSearchParams({
      filter: JSON.stringify({ name: { input: '=' + name }, isactive: 'Y' }),
      page_size: '2',
    })
    const data = await api<{ rows: Row[] }>('/data/sys_portal?' + query, 'GET', undefined, {
      signal,
    })
    if (data.rows.length !== 1 || data.rows[0]?.name !== name)
      throw new Error('未找到唯一的「CRM 我的待办」门户配置')
    const id = data.rows[0].id
    const config = await api<PortalLayout>(`/a/portal/${id}/layout`, 'GET', undefined, { signal })
    if (signal.aborted) return
    portal.value = id
    layout.value = config
  } catch (e) {
    if (!signal.aborted) {
      if (userID) layoutError.value = (e as Error).message
      else error.value = (e as Error).message
    }
  } finally {
    if (!signal.aborted) actor.value = userID
  }
}
watch([actor, widgets, scope, period, refresh], () => {
  const signal = reads.start()
  cards.value = {}
  errors.value = {}
  if (!actor.value) return
  const load = portalCards(actor.value, scope.value === 'team', period.value, menu.value, signal)
  for (const { key } of widgets.value) {
    void load(key)
      .then((card) => {
        if (!signal.aborted) cards.value[key] = card
      })
      .catch((e: Error) => {
        if (!signal.aborted) errors.value[key] = e.message
      })
  }
})
async function openSettings() {
  if (!portal.value) return
  const id = portal.value
  try {
    const latest = await api<PortalLayout>(`/a/portal/${id}/layout`)
    if (id !== portal.value) return
    layout.value = latest
    layoutError.value = ''
    drawer.value = true
  } catch (e) {
    layoutError.value = (e as Error).message
  }
}
function save(value: PortalLayout) {
  layout.value = value
  drawer.value = false
}
function openLine(card: Card, line: Line) {
  if (line.target) drill.value = line.target
  else if (line.id) record.value = { table: card.target.table, id: line.id }
}
function openReport(key: string) {
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: key }))
}
function heading(key: Widget) {
  return ['customers', 'deals', 'ranking'].includes(key)
    ? periods[period.value] + title(key)
    : title(key)
}
function barWidth(card: Card, line: Line) {
  return (
    Math.max(
      0,
      (100 * (line.amount ?? 0)) / Math.max(1, ...(card.lines ?? []).map((l) => l.amount ?? 0)),
    ) + '%'
  )
}
function clearRecord() {
  record.value = undefined
  refresh.value++
}
function policyChanged() {
  drawer.value = false
  drill.value = undefined
  record.value = undefined
  void initialize()
}
onMounted(() => {
  void initialize()
  window.addEventListener('xhsky-policy-changed', policyChanged)
})
onUnmounted(() => window.removeEventListener('xhsky-policy-changed', policyChanged))
function closeList() {
  drill.value = undefined
  refresh.value++
}
</script>
<template>
  <CrmList v-if="drill" :target="drill" @close="closeList" />
  <main v-else class="crm-page">
    <header class="crm-toolbar">
      <h1>CRM 首页</h1>
      <span class="crm-muted">
        {{ periods[period] }} · {{ scope === 'mine' ? '本人' : '我的团队' }}
      </span>
      <span class="crm-spacer"></span>
      <label>
        范围
        <select v-model="scope">
          <option value="mine">本人</option>
          <option value="team">团队</option>
        </select>
      </label>
      <label>
        期间
        <select v-model="period">
          <option v-for="(name, key) in periods" :key="key" :value="key">{{ name }}</option>
        </select>
      </label>
      <button :disabled="!layout" @click="openSettings">布局设置</button>
    </header>
    <p v-if="error" role="alert">
      {{ error }}
      <button @click="initialize">重试</button>
    </p>
    <p v-if="layoutError" class="crm-muted" role="alert">
      布局设置不可用：{{ layoutError }}
      <button @click="initialize">重试</button>
    </p>
    <section class="crm-grid">
      <article v-for="w in widgets" :key="w.key" class="crm-panel" :style="{ '--span': w.width }">
        <header>
          <h2>{{ heading(w.key) }}</h2>
          <button v-if="cards[w.key]?.report" @click="openReport(cards[w.key]!.report!)">
            查看报表
          </button>
          <button v-else-if="cards[w.key]?.lines" @click="drill = cards[w.key]!.target">
            全部
          </button>
        </header>
        <p v-if="errors[w.key]" role="alert">{{ errors[w.key] }}</p>
        <p v-else-if="!cards[w.key]" class="crm-muted">加载中…</p>
        <template v-else>
          <button
            v-if="cards[w.key]!.value !== undefined"
            class="crm-kpi"
            @click="drill = cards[w.key]!.target"
          >
            {{ cards[w.key]!.value }}
          </button>
          <small v-if="cards[w.key]!.detail">{{ cards[w.key]!.detail }}</small>
          <ul
            v-if="cards[w.key]!.lines?.length"
            class="crm-lines"
            :class="{ 'crm-trend': w.key === 'leads' }"
          >
            <li
              v-for="(line, i) in cards[w.key]!.lines!.slice(
                0,
                ['funnel', 'leads'].includes(w.key) ? undefined : 5,
              )"
              :key="line.id ?? line.name"
            >
              <button
                :class="{ 'crm-bar-row': line.amount !== undefined }"
                @click="openLine(cards[w.key]!, line)"
              >
                <span>{{ line.name }}</span>
                <span v-if="line.amount !== undefined" class="crm-bar-track">
                  <i
                    :style="{
                      width: barWidth(cards[w.key]!, line),
                      opacity: Math.max(0.45, 1 - i * 0.12),
                    }"
                  ></i>
                </span>
                <small>{{ line.detail }}</small>
              </button>
            </li>
          </ul>
          <p v-else-if="cards[w.key]!.lines" class="crm-muted">暂无符合条件的数据</p>
        </template>
      </article>
    </section>
    <p v-if="!widgets.length">当前布局已隐藏全部组件。</p>
    <LayoutDrawer
      v-if="drawer && layout && portal"
      :layout="layout"
      :portal="portal"
      @saved="save"
      @close="drawer = false"
    />
    <DataPage
      v-if="record"
      :table="record.table"
      label="查看记录"
      :record="record"
      @record-close="clearRecord"
    />
  </main>
</template>
