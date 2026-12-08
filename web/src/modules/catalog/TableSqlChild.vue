<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type ParentRecord, type Tab } from '../../api'
import { ApiError } from '../../api/client'
import { useOneToOneChild } from '../../composables/useOneToOneChild'
import ObjectForm from '../../components/object/ObjectForm.vue'
interface SqlState {
  table: string
  operation?: 'create_table' | 'add_columns'
  state:
    | 'table_missing'
    | 'ready'
    | 'missing_columns'
    | 'in_sync'
    | 'failed'
    | 'stale'
    | 'unsupported'
    | 'protected'
  sql_create: string
  missing_columns: { name: string; label: string }[]
  statement_count: number
  sharing?: { cross_tenant_shared: boolean; can_edit: boolean }
  security_admin: boolean
  can_generate: boolean
  can_inspect: boolean
  can_execute: boolean
  execution_error: string
  definition_error: string
  last_execution: { at: string; success: boolean; statement_count: number } | null
  menu_conditions: {
    menu_item: boolean
    active: boolean
    category_active: boolean
    subsystem_active: boolean
    query_mask: boolean
    creator_group_read: boolean
    physical_ready: boolean
    published: boolean
  }
}
const props = defineProps<{ relation: Tab; parent: ParentRecord; readonly?: boolean }>()
const emit = defineEmits<{ loaded: [total: number]; jump: [table: string, id: number] }>()
const {
  form,
  groups,
  logGroups,
  dirty,
  error,
  loading,
  finding,
  busy,
  isNew,
  canSave,
  found,
  viewOnly,
  locked,
  model,
  cancel,
  save,
  validate,
  load,
} = useOneToOneChild(props, (total) => emit('loaded', total))
const state = ref<SqlState>()
const stateError = ref('')
const pending = ref(false)
const confirmVisible = ref(false)
const confirmation = ref({ sql: '', count: 0, table: '' })
let requestID = 0
const endpoint = () => `/forms/${props.parent.id}/table-sql`
async function refreshState() {
  const id = ++requestID
  try {
    const result = await api<SqlState>(endpoint())
    if (id === requestID) {
      state.value = result
      stateError.value = ''
    }
  } catch (e) {
    if (id === requestID) {
      state.value = undefined
      stateError.value = (e as Error).message
    }
  }
}
watch(
  () => [props.parent.table, props.parent.id],
  () => {
    state.value = undefined
    void refreshState()
  },
  { immediate: true },
)
const disabled = computed(() => pending.value || busy.value || dirty.value || !!props.readonly)
async function generate(source: 'R' | 'S') {
  if (disabled.value) return
  pending.value = true
  try {
    state.value = await api<SqlState>(`${endpoint()}/generate`, 'POST', { source })
    stateError.value = ''
    await load()
  } catch (e) {
    const message = (e as Error).message
    await Promise.all([refreshState(), load()])
    stateError.value = message
  } finally {
    pending.value = false
  }
}
async function toggleSharing() {
  const sharing = state.value?.sharing
  if (!sharing?.can_edit || disabled.value) return
  const parent = props.parent.id
  pending.value = true
  try {
    const updated = await api<SqlState>(`${endpoint()}/sharing`, 'POST', {
      cross_tenant_shared: !sharing.cross_tenant_shared,
    })
    if (props.parent.id === parent) {
      state.value = updated
      stateError.value = ''
    }
  } catch (e) {
    if (props.parent.id === parent) {
      await refreshState()
      stateError.value = (e as Error).message
    }
  } finally {
    pending.value = false
  }
}
function openConfirm() {
  if (!state.value?.can_execute || disabled.value) return
  confirmation.value = {
    sql: state.value.sql_create,
    count: state.value.statement_count,
    table: state.value.table,
  }
  confirmVisible.value = true
}
async function execute() {
  if (disabled.value) return
  pending.value = true
  confirmVisible.value = false
  try {
    state.value = await api<SqlState>(`${endpoint()}/execute`, 'POST', {
      sql_create: confirmation.value.sql,
    })
    stateError.value = ''
    await load()
  } catch (e) {
    const message = (e as Error).message
    await Promise.all([refreshState(), load()])
    stateError.value =
      e instanceof ApiError && e.status === 409
        ? `${message}；请重新生成语句后再确认执行。`
        : message
  } finally {
    pending.value = false
  }
}
const labels: Record<SqlState['state'], string> = {
  table_missing: '物理表未创建',
  ready: '待执行',
  missing_columns: '缺少列',
  in_sync: '已与定义一致',
  failed: '执行失败',
  stale: '定义已变化',
  unsupported: '不支持',
  protected: '受保护',
}
const menuItems = [
  ['menu_item', '菜单项：是'],
  ['active', '可用'],
  ['category_active', '表类别可用'],
  ['subsystem_active', '子系统可用'],
  ['query_mask', '表权限含查询'],
  ['creator_group_read', '建表人所在权限组有查询权限'],
  ['physical_ready', '物理列齐全'],
  ['published', '已发布'],
] as const
const operationLabel = computed(() => (state.value?.operation === 'create_table' ? '建表' : '补列'))
defineExpose({ hasDirty: () => dirty.value, validate, save })
</script>
<template>
  <section class="table-sql-child" :aria-label="relation.label" :aria-busy="pending || busy">
    <div>
      <strong>{{ relation.label }}</strong>
      <span class="muted">一对一关联</span>
    </div>
    <a-alert v-if="stateError || error" type="error" role="alert">
      {{ stateError || error }}
    </a-alert>
    <a-button v-if="!state && stateError" @click="refreshState">重新读取状态</a-button>
    <a-spin v-if="!state && !stateError" tip="正在读取表SQL状态" />
    <div v-if="state" class="sql-status">
      <label v-if="state.sharing">
        <input
          type="checkbox"
          :checked="state.sharing.cross_tenant_shared"
          :disabled="disabled || !state.sharing.can_edit"
          @click.prevent="toggleSharing"
        />
        跨租户共享
      </label>
      <span v-if="state.sharing?.cross_tenant_shared && state.sharing.can_edit" class="muted">
        首次发布前移除租户和组织字段后，其他租户中有目录权限的用户即可访问。
      </span>
      <div>
        <strong class="status-label">
          {{
            state.state === 'missing_columns'
              ? `缺少 ${state.missing_columns.length} 列`
              : labels[state.state]
          }}
        </strong>
        <span v-if="state.state === 'table_missing'">
          数据库中还没有表 {{ state.table }}。生成并执行建表语句后将创建该表。
        </span>
        <span v-else-if="state.state === 'ready'">已按当前定义生成建表语句，确认无误后执行。</span>
        <span v-else-if="state.state === 'missing_columns'">
          物理表 {{ state.table }} 已存在；定义中没有对应物理列：{{
            state.missing_columns
              .map((c) => `${c.name.toUpperCase()}${c.label ? `（${c.label}）` : ''}`)
              .join('、')
          }}。
        </span>
        <span v-else-if="state.state === 'in_sync'">
          {{
            state.last_execution?.success
              ? `执行成功（${state.last_execution.statement_count} 条）。`
              : ''
          }}
          <template v-if="!state.menu_conditions.published">
            请在“重新装载”中发布，发布后字段与菜单生效。
          </template>
        </span>
        <span v-else-if="state.state === 'failed'">
          已整体回滚，数据库未改变。{{ state.execution_error }}
        </span>
        <span v-else-if="state.state === 'stale'">
          {{ state.definition_error || '生成语句后字段定义又有修改，请重新生成后执行。' }}
        </span>
        <span v-else-if="state.state === 'unsupported'">
          该表单基于视图或逻辑表，不能生成或执行建表、补列语句。
        </span>
        <span v-else>该表受保护，不能生成或执行语句。</span>
      </div>
      <div v-if="!state.security_admin && state.state !== 'protected'" class="muted">
        执行建表、补列语句仅限安全管理员。你可以生成和查看语句，请联系安全管理员执行。
      </div>
      <div v-if="state.state !== 'protected'" class="sql-actions">
        <a-button
          v-if="state.can_generate && state.state !== 'in_sync'"
          :type="state.can_execute ? 'secondary' : 'primary'"
          :disabled="disabled"
          @click="generate('R')"
        >
          {{ state.state === 'table_missing' ? '生成' : '重新生成' }}{{ operationLabel }}语句
        </a-button>
        <a-button v-if="state.can_execute" type="primary" :disabled="disabled" @click="openConfirm">
          执行{{ operationLabel }}语句
        </a-button>
        <a-button v-if="state.can_inspect" :disabled="disabled" @click="generate('S')">
          按数据库表生成 SQL
        </a-button>
        <span v-if="pending" role="status">正在处理，请稍候…</span>
        <span v-else class="muted">
          {{ dirty ? '请先保存或取消字段修改' : '只增加列，不删除、不改名、不改类型' }}
        </span>
      </div>
      <div class="menu-conditions">
        <span>菜单显示条件</span>
        <span
          v-for="[key, label] in menuItems"
          :key="key"
          :class="state.menu_conditions[key] ? 'met' : 'unmet'"
        >
          {{ state.menu_conditions[key] ? '✓' : '！' }} {{ label }}
          <template v-if="key === 'published' && !state.menu_conditions[key]">
            ：请“重新装载”
          </template>
        </span>
      </div>
    </div>
    <a-spin v-if="finding || loading" tip="正在读取关联档案" />
    <template v-else-if="found">
      <div class="sql-actions">
        <a-button
          v-if="viewOnly && !readonly && !locked && model?.mask.includes('M')"
          :disabled="busy || pending"
          @click="viewOnly = false"
        >
          进入编辑
        </a-button>
        <a-button v-if="dirty" type="primary" :disabled="busy || !canSave" @click="save">
          保存{{ relation.label }}
        </a-button>
        <a-button v-if="dirty" :disabled="busy || pending" @click="cancel">取消修改</a-button>
        <span v-if="dirty">有未保存的修改，也可随主对象保存</span>
      </div>
      <ObjectForm
        v-model="form"
        :groups="[...groups, ...logGroups]"
        :readonly="!canSave || busy || pending"
        :is-new="isNew"
        :dirty="dirty"
        :columns="2"
        @dirty="dirty = true"
        @save="save"
        @jump="(table, id) => emit('jump', table, id)"
      />
    </template>
    <a-modal
      v-model:visible="confirmVisible"
      title="确认执行语句"
      :mask-closable="false"
      ok-text="确认执行"
      cancel-text="取消"
      @ok="execute"
    >
      <p>
        将对表 {{ confirmation.table }} 执行以下
        {{ confirmation.count }} 条语句。执行后新增的列不会被自动删除。
      </p>
      <pre>{{ confirmation.sql }}</pre>
      <ul>
        <li>执行前服务器按当前定义重新生成语句，与上面一致才执行</li>
        <li>在一个事务中执行，任一条失败则全部回滚</li>
        <li>执行人、时间与语句记入修改日志和审计日志</li>
        <li>执行后请在“重新装载”中发布，字段和菜单才会生效</li>
      </ul>
    </a-modal>
  </section>
</template>
<style scoped>
.table-sql-child {
  display: grid;
  gap: var(--density-gap);
  min-width: 0;
}
.sql-status {
  display: grid;
  gap: var(--density-gap);
  padding: var(--density-small);
  border: 1px solid var(--border);
  background: var(--color-fill-1);
}
.status-label {
  margin-right: 12px;
  color: rgb(var(--primary-6));
}
.sql-actions,
.menu-conditions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--density-gap);
}
.menu-conditions {
  border-top: 1px solid var(--border);
  padding-top: var(--density-small);
}
.muted {
  color: var(--color-text-3);
}
.met {
  color: rgb(var(--green-6));
}
.unmet {
  color: rgb(var(--orangered-6));
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  padding: 12px;
  background: var(--color-fill-2);
}
ul {
  padding-left: 18px;
  color: var(--color-text-2);
}
</style>
