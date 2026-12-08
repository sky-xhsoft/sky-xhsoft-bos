<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ApiError } from '../../api'
import { getDefinition, type DefinitionView, type Filter } from './definition'
import { exportReport, formatValue, pivot, runReport, type Result, type RunInput } from './runtime'
import FiltersEditor from './FiltersEditor.vue'
import DefinitionEditor from './DefinitionEditor.vue'
const props = defineProps<{ id: number; query?: boolean; fromEditor?: boolean }>()
const view = ref<DefinitionView>()
const filters = ref<Filter[]>([])
const parameters = ref<Record<string, string>>({})
const result = ref<Result>()
const busy = ref(false)
const error = ref('')
const showPublicationHint = ref(false)
const defining = ref(false)
const canModify = ref(false)
const grid = computed(() => (result.value ? pivot(result.value) : undefined))
const canRun = computed(
  () =>
    view.value &&
    view.value.runtime_status !== 'unmigrated' &&
    (props.query || view.value.runtime_status !== 'empty'),
)
let ticket = 0
async function load() {
  const current = ++ticket
  busy.value = true
  error.value = ''
  showPublicationHint.value = false
  view.value = undefined
  result.value = undefined
  filters.value = []
  parameters.value = {}
  try {
    const v = await getDefinition(props.id, props.query, true)
    if (current !== ticket) return
    view.value = v
    canModify.value = !!v.can_modify
    for (const p of v.parameters ?? []) parameters.value[p.name] = p.defaultvalue ?? ''
  } catch (e) {
    if (current === ticket) {
      error.value = (e as Error).message
      showPublicationHint.value = !!props.fromEditor && e instanceof ApiError && e.status === 403
    }
  } finally {
    if (current === ticket) busy.value = false
  }
}
watch([() => props.id, () => props.query], load, { immediate: true })
onBeforeUnmount(() => ticket++)
function input(): RunInput {
  return {
    revision: view.value!.revision,
    filters: filters.value,
    parameters: Object.fromEntries(
      Object.entries(parameters.value).map(([k, v]) => [k, v === '' ? [] : v.split('\n')]),
    ),
  }
}
async function run(format?: 'csv' | 'xlsx', layout: 'pivot' | 'flat' = 'pivot') {
  if (!canRun.value || busy.value) return
  const current = ticket
  busy.value = true
  error.value = ''
  if (!format) result.value = undefined
  try {
    if (format) await exportReport(props.id, !!props.query, input(), format, layout)
    else {
      const data = await runReport(props.id, !!props.query, input())
      if (current === ticket) result.value = data
    }
  } catch (e) {
    if (current === ticket) error.value = (e as Error).message
  } finally {
    if (current === ticket) busy.value = false
  }
}
async function saved() {
  defining.value = false
  await load()
  window.dispatchEvent(new Event('xhsky-policy-changed'))
}
</script>
<template>
  <section class="ba-runtime" data-testid="ba-runtime">
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-alert v-if="showPublicationHint" type="info">
      新建或修改的报表定义须重新装载系统结构后生效。
    </a-alert>
    <a-spin v-if="busy" tip="正在处理报表…" />
    <template v-if="view">
      <h3>{{ view.name }} · 报表查询条件</h3>
      <a-alert v-for="warning in view.warnings" :key="warning" type="warning">
        {{ warning }}
      </a-alert>
      <a-alert v-if="!query && view.runtime_status === 'empty'" type="warning">
        请先在报表配置中添加度量，再重新装载系统结构。
      </a-alert>
      <div class="parameters">
        <label v-for="p in view.parameters" :key="p.name">
          {{ p.description }}{{ p.nullable === 'Y' ? '' : ' *' }}
          <a-textarea
            v-if="p.selectiontype === 'M'"
            v-model="parameters[p.name]"
            :textarea-attrs="{ 'aria-label': p.description }"
            placeholder="每行一个值"
            :disabled="busy"
          />
          <a-input
            v-else
            v-model="parameters[p.name]"
            :input-attrs="{ 'aria-label': p.description }"
            :placeholder="p.paratype === 'D' ? 'YYYY-MM-DD' : ''"
            :disabled="busy"
          />
        </label>
      </div>
      <FiltersEditor
        v-model="filters"
        :fields="view.fields"
        :table="view.source_table"
        :disabled="busy"
      />
      <a-space wrap>
        <a-button type="primary" :disabled="busy || !canRun" @click="run()">运行查询</a-button>
        <a-button :disabled="busy || !canRun || view.can_export === false" @click="run('csv')">
          导出CSV
        </a-button>
        <a-button :disabled="busy || !canRun || view.can_export === false" @click="run('xlsx')">
          导出XLSX
        </a-button>
        <a-button
          :disabled="busy || !canRun || view.can_export === false"
          @click="run('csv', 'flat')"
        >
          快速导出明细CSV
        </a-button>
        <a-button v-if="canModify" :disabled="busy" @click="defining = true">修改报表定义</a-button>
        <a-button :disabled="busy" @click="load">重新加载</a-button>
      </a-space>
      <template v-if="result && grid">
        <p>
          事实数据 {{ result.source_rows }} 行 · 汇总结果
          {{ result.rows.length }} 项（含已启用的行列小计/总计）
        </p>
        <a-empty v-if="!result.rows.length" description="没有符合条件的数据" />
        <div v-else class="result-scroll">
          <table data-testid="ba-result">
            <thead>
              <tr>
                <th v-for="d in grid.rowDimensions" :key="d.key">{{ d.label }}</th>
                <template v-for="col in grid.columns" :key="col.key">
                  <th v-for="fact in grid.facts" :key="fact.key">
                    {{ col.labels.join(' / ') }} {{ fact.label }}
                  </th>
                </template>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in grid.rows" :key="row.key">
                <th v-for="(label, i) in row.labels" :key="i">{{ label }}</th>
                <template v-for="col in grid.columns" :key="col.key">
                  <td v-for="fact in grid.facts" :key="fact.key">
                    {{ formatValue(row.cells.get(col.key)?.[fact.key], fact.format) }}
                  </td>
                </template>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </template>
    <DefinitionEditor
      v-if="defining"
      :id="id"
      :query="query"
      @close="defining = false"
      @saved="saved"
    />
  </section>
</template>
<style scoped>
.ba-runtime {
  display: grid;
  gap: 12px;
  min-width: 0;
}
.parameters {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}
.parameters label {
  flex: 1;
  min-width: 200px;
}
.result-scroll {
  overflow: auto;
  max-height: 65vh;
}
table {
  border-collapse: collapse;
  white-space: nowrap;
  width: 100%;
}
th,
td {
  padding: 8px 12px;
  border: 1px solid var(--color-border-2);
  text-align: right;
}
th {
  background: var(--color-fill-2);
}
</style>
