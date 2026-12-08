<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, editable, type Model, type Row } from '../../api'
import { useLatestRequest } from '../../composables/useLatestRequest'
import { optionChoices, type OptionChoice } from '../../components/common/optionChoices'
import DataPage from '../../views/DataPage.vue'
import {
  label,
  listRows,
  money,
  numeric,
  periodRange,
  crmToday,
  periods,
  stages,
  type CrmRecord,
  type Drill,
  type Filters,
  type Period,
  type Stage,
} from './data'
import { moveOpportunity, stageColumns, statePath, type StateView } from './board'
import CrmList from './CrmList.vue'
import './crm.css'

const table = 'crm_opportunity'
const rows = ref<Row[]>([]),
  dict = ref<Stage[]>([]),
  model = ref<Model>()
const owner = ref(0),
  period = ref<Period | ''>('quarter'),
  search = ref(''),
  reload = ref(0)
const busy = ref(false),
  moving = ref(false),
  failure = ref(''),
  readError = ref('')
const quoteRemedy = ref(false)
const drag = ref<number>(),
  over = ref<number>(),
  rejected = ref<Row>(),
  won = ref<Row>()
const drill = ref<Drill>(),
  record = ref<CrmRecord>(),
  parent = ref<{ table: string; id: number }>()
const reads = useLatestRequest()
const filter = computed<Filters>(() => ({
  isactive: 'Y',
  ...(period.value ? { expected_on: periodRange(period.value, crmToday()) } : {}),
}))
const owners = computed(() => {
  const values = new Map(
    rows.value
      .filter((r) => r.assignee_id != null)
      .map((r) => [Number(r.assignee_id), label(r, 'assignee_id')]),
  )
  return [...values.entries()].sort((a, b) => a[1].localeCompare(b[1]))
})
const scoped = computed(() =>
  rows.value.filter((r) => !owner.value || Number(r.assignee_id) === owner.value),
)
const columns = computed(() => stageColumns(dict.value, scoped.value, search.value))
const openRows = computed(() =>
  columns.value.filter((c) => c.stage.terminal_flag === 'N').flatMap((c) => c.rows),
)
const summary = computed(() => {
  if (!openRows.value.every((r) => r.expected_amount != null && r.probability != null))
    return openRows.value.length + ' 个'
  const total = openRows.value.reduce((n, r) => n + numeric(r, 'expected_amount'), 0)
  const weighted = openRows.value.reduce(
    (n, r) => n + (numeric(r, 'expected_amount') * numeric(r, 'probability')) / 100,
    0,
  )
  return openRows.value.length + ' 个 · ' + money(total) + ' · 加权 ' + money(weighted)
})
watch(
  [filter, reload],
  async () => {
    const signal = reads.start()
    busy.value = true
    readError.value = ''
    rows.value = []
    dict.value = []
    model.value = undefined
    try {
      const [data, st, meta] = await Promise.all([
        listRows(table, filter.value, signal),
        stages(signal),
        api<Model>('/meta/' + table, 'GET', undefined, { signal }),
      ])
      if (signal.aborted) return
      rows.value = data
      dict.value = st
      model.value = meta
      if (owner.value && !owners.value.some(([id]) => id === owner.value)) owner.value = 0
    } catch (e) {
      if (!signal.aborted) readError.value = (e as Error).message
    } finally {
      if (!signal.aborted) busy.value = false
    }
  },
  { immediate: true },
)

interface Pending {
  row: Row
  stage: Stage
  view: StateView
  original?: Row
}
const pending = ref<Pending>(),
  options = ref<OptionChoice[]>([])
const reason = ref(''),
  competitor = ref(''),
  notes = ref('')
const writable = (key: string) =>
  model.value?.fields.some((f) => f.key === key && editable(f, false))
const lost = computed(
  () => pending.value?.stage.terminal_flag === 'Y' && pending.value.stage.won_flag === 'N',
)
const terminalWon = computed(() => pending.value?.stage.won_flag === 'Y')
const confirmation = computed(
  () =>
    pending.value?.view.choices.find((c) => c.target === String(pending.value?.stage.id))
      ?.confirmation,
)
function openObject(tableName: string, id: number | null, from?: Row) {
  parent.value = from ? { table, id: from.id } : undefined
  record.value = { table: tableName, id }
}
function showList() {
  drill.value = {
    table,
    label: '商机列表',
    filter: { ...filter.value, ...(owner.value ? { assignee_id: owner.value } : {}) },
    ids: search.value.trim() ? columns.value.flatMap((c) => c.rows.map((r) => r.id)) : undefined,
  }
}
function showQuotes(row: Row) {
  drill.value = {
    table: 'crm_quote',
    label: '请选择已接受的报价，在报价对象上生成合同',
    filter: {
      isactive: 'Y',
      opportunity_id: row.id,
      quote_state: 'ACCEPTED',
      superseded_flag: 'N',
    },
  }
}
function reject(row: Row, stage: Stage, e: unknown) {
  quoteRemedy.value = stage.code === 'OFFER'
  rejected.value = row
  failure.value =
    '无法推进到「' + stage.name + '」：' + label(row, 'name') + '。' + (e as Error).message
}
async function drop(stage: Stage, id = drag.value) {
  drag.value = undefined
  over.value = undefined
  const row = rows.value.find((r) => r.id === id)
  if (
    !row ||
    !stage.id ||
    String(row.stage_id) === String(stage.id) ||
    moving.value ||
    pending.value
  )
    return
  moving.value = true
  failure.value = ''
  won.value = undefined
  rejected.value = undefined
  try {
    const view = await api<StateView>(statePath(row.id))
    if (view.source !== String(row.stage_id)) throw new Error('源阶段已变化，请刷新看板')
    const edge = view.choices.find((c) => c.target === String(stage.id))
    if (stage.terminal_flag === 'Y' || edge?.confirmation) {
      let original: Row | undefined
      if (stage.terminal_flag === 'Y' && stage.won_flag === 'N') {
        const group = model.value?.fields.find((f) => f.key === 'loss_reason')?.option_group
        if (!group || !writable('loss_reason')) throw new Error('缺少可填写的输单原因字段或选项组')
        const [values, object] = await Promise.all([
          optionChoices(group),
          api<Row>('/data/' + table + '/' + row.id),
        ])
        options.value = values
        original = object
        reason.value = String(object.loss_reason ?? '')
        competitor.value = String(object.competitor ?? '')
        notes.value = String(object.loss_note ?? '')
      }
      pending.value = { row, stage, view, original }
    } else {
      await moveOpportunity(row, stage, view, false)
      reload.value++
    }
  } catch (e) {
    reject(row, stage, e)
    reload.value++
  } finally {
    moving.value = false
  }
}
async function confirm() {
  const op = pending.value
  if (!op || moving.value || (lost.value && !reason.value)) return
  moving.value = true
  let saved = false
  try {
    let view = op.view
    if (lost.value) {
      const edits: Filters = { loss_reason: reason.value }
      if (writable('competitor')) edits.competitor = competitor.value
      if (writable('loss_note')) edits.loss_note = notes.value
      for (const key of Object.keys(edits)) {
        if (String(edits[key] ?? '') === String(op.original?.[key] ?? '')) delete edits[key]
      }
      if (Object.keys(edits).length) {
        const fresh = await api<StateView>(statePath(op.row.id))
        if (fresh.source !== view.source || fresh.version !== view.version)
          throw new Error('记录已变化，请重新打开输单窗口')
        await api('/data/' + table + '/' + op.row.id, 'PATCH', edits)
        saved = true
        view = await api<StateView>(statePath(op.row.id))
      }
    }
    await moveOpportunity(op.row, op.stage, view, true)
    if (terminalWon.value) won.value = op.row
  } catch (e) {
    reject(op.row, op.stage, e)
    if (saved) failure.value += '。输单资料已保存。'
  } finally {
    pending.value = undefined
    moving.value = false
    reload.value++
  }
}
function finishRecord() {
  record.value = undefined
  parent.value = undefined
  reload.value++
}
function startDrag(event: DragEvent, row: Row) {
  drag.value = row.id
  event.dataTransfer?.setData('text/plain', String(row.id))
}
function selectStage(event: Event, row: Row) {
  const select = event.target as HTMLSelectElement
  const stage = dict.value.find((s) => s.id === Number(select.value))
  select.value = ''
  if (stage) void drop(stage, row.id)
}
function clearDrag() {
  drag.value = undefined
  over.value = undefined
}
function policyChanged() {
  pending.value = undefined
  won.value = undefined
  rejected.value = undefined
  failure.value = ''
  record.value = undefined
  drill.value = undefined
  reload.value++
}
onMounted(() => window.addEventListener('xhsky-policy-changed', policyChanged))
onUnmounted(() => window.removeEventListener('xhsky-policy-changed', policyChanged))
function closeList() {
  drill.value = undefined
  reload.value++
}
</script>
<template>
  <CrmList v-if="drill" :target="drill" @close="closeList" />
  <main v-else class="crm-page">
    <header class="crm-toolbar">
      <h1>商机看板</h1>
      <span v-if="!busy && !readError" class="crm-muted">进行中 {{ summary }}</span>
      <span class="crm-spacer"></span>
      <label>
        负责人
        <select v-model.number="owner">
          <option :value="0">全部</option>
          <option v-for="[id, name] in owners" :key="id" :value="id">{{ name }}</option>
        </select>
      </label>
      <label>
        预计成交
        <select v-model="period" :disabled="moving">
          <option value="">全部</option>
          <option v-for="(name, k) in periods" :key="k" :value="k">{{ name }}</option>
        </select>
      </label>
      <input v-model="search" aria-label="搜索商机或客户" placeholder="搜索商机 / 客户" />
      <button v-if="model?.mask.includes('A')" class="crm-primary" @click="openObject(table, null)">
        新增商机
      </button>
      <button :disabled="busy || !!readError" @click="showList">列表视图</button>
    </header>
    <div v-if="failure && rejected" role="alert" class="crm-notice">
      <span>{{ failure }}</span>
      <button @click="openObject(table, rejected.id)">打开商机</button>
      <button v-if="quoteRemedy" @click="openObject('crm_quote', null, rejected)">新建报价</button>
    </div>
    <div v-if="won" class="crm-notice" role="status">
      已赢单，金额与阶段已锁定。
      <button @click="showQuotes(won)">生成合同</button>
    </div>
    <p v-if="readError" role="alert">
      {{ readError }}
      <button @click="reload++">刷新</button>
    </p>
    <p v-else-if="busy">加载中…</p>
    <p v-else-if="!columns.length">暂无可见商机阶段。</p>
    <section v-else class="crm-board" aria-label="按阶段排列的商机">
      <section
        v-for="col in columns"
        :key="col.stage.id"
        class="crm-column"
        :class="{ 'is-over': over === col.stage.id }"
        @dragover.prevent="drag && (over = col.stage.id)"
        @drop.prevent="drop(col.stage)"
      >
        <header>
          <h2>
            {{ col.stage.name }}
            <small v-if="col.stage.id">{{ col.stage.probability }}%</small>
          </h2>
          <small>
            {{ col.amount === null ? '—' : money(col.amount) }} · {{ col.rows.length }} 个
          </small>
        </header>
        <article
          v-for="row in col.rows"
          :key="row.id"
          class="crm-card"
          :draggable="!moving && row._writable !== false"
          @dragstart="startDrag($event, row)"
          @dragend="clearDrag"
        >
          <button @click="openObject(table, row.id)">{{ label(row, 'name') }}</button>
          <span>{{ label(row, 'account_id') }}</span>
          <footer>
            <strong>
              {{ row.expected_amount == null ? '—' : money(Number(row.expected_amount)) }}
            </strong>
            <small>
              {{ label(row, 'assignee_id') }} · {{ String(row.expected_on ?? '—').slice(0, 10) }}
            </small>
          </footer>
          <select
            v-if="row._writable !== false"
            class="crm-move"
            aria-label="移动到阶段"
            :disabled="moving"
            value=""
            @change="selectStage($event, row)"
          >
            <option value="" disabled>移动到…</option>
            <option v-for="stage in dict" :key="stage.id" :value="stage.id">
              {{ stage.name }}
            </option>
          </select>
        </article>
      </section>
    </section>
    <a-modal
      :visible="!!pending"
      :title="
        pending
          ? (lost ? '标记为输单' : terminalWon ? '标记为赢单' : '确认阶段流转') +
            ' · ' +
            label(pending.row, 'name')
          : ''
      "
      :mask-closable="!moving"
      :closable="!moving"
      @cancel="!moving && (pending = undefined)"
    >
      <div v-if="pending" class="crm-dialog">
        <p v-if="pending.stage.terminal_flag === 'Y'">
          确认后金额与阶段将锁定。{{ terminalWon ? '赢单后可从已接受的报价生成合同。' : '' }}
        </p>
        <p v-if="confirmation">{{ confirmation }}</p>
        <template v-if="lost">
          <small>确认时先保存输单资料，再提交流转。</small>
          <label>
            输单原因（必填）
            <select v-model="reason" required>
              <option value="" disabled>请选择原因</option>
              <option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option>
            </select>
          </label>
          <label>
            竞争对手
            <input
              v-model="competitor"
              :disabled="!writable('competitor')"
              :placeholder="writable('competitor') ? '请输入' : '当前表单无可写字段'"
            />
          </label>
          <label>
            说明
            <textarea
              v-model="notes"
              :disabled="!writable('loss_note')"
              :placeholder="writable('loss_note') ? '请输入' : '当前表单无可写字段'"
            ></textarea>
          </label>
        </template>
      </div>
      <template #footer>
        <button :disabled="moving" @click="pending = undefined">取消</button>
        <button :disabled="moving || (lost && !reason)" @click="confirm">
          {{ lost ? '确认输单' : terminalWon ? '确认赢单' : '确认流转' }}
        </button>
      </template>
    </a-modal>
    <DataPage
      v-if="record"
      :table="record.table"
      :record="record"
      :record-parent="parent"
      label="商机看板"
      @record-close="finishRecord"
    />
  </main>
</template>
