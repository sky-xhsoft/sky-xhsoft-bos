<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { confirmDiscard } from '../../components/common/discard'
import { Message } from '../../components/common/messages'
import { api, type Field, type Model } from '../../api'
import type { Scope } from './ScopeEditor.vue'
import type { RelationPolicy } from './RelationPolicyEditor.vue'
import PermissionGrid from './PermissionGrid.vue'
import PermissionTree from './PermissionTree.vue'
import ScopePanel from './ScopePanel.vue'
import { hasScope, usePermissionDraft, type Chip, type Grant } from './usePermissionDraft'

interface GroupOption {
  id: number
  name: string
  sys_client_id?: number | string | null
}
const props = defineProps<{ groupId: number; memberCount?: number }>()
const emit = defineEmits<{ close: [] }>()
const draft = usePermissionDraft()
const { matrix, error, busy, search, chip, selection, changed, visible, counts } = draft
const current = ref(props.groupId)
const groups = ref<GroupOption[]>([])
const editing = ref<Grant>()
const fields = ref<Field[]>([])
const drawer = ref(false)
const narrow = ref(false)
const copyOpen = ref(false)
const copySource = ref<number>()
let media: MediaQueryList | undefined
const onMedia = () => (narrow.value = !!media?.matches)

onMounted(() => {
  if (typeof window.matchMedia === 'function') {
    media = window.matchMedia('(max-width: 900px)')
    narrow.value = media.matches
    media.addEventListener?.('change', onMedia)
  }
  void loadGroups()
})
onBeforeUnmount(() => media?.removeEventListener?.('change', onMedia))
watch(
  () => props.groupId,
  (id) => {
    current.value = id
    editing.value = undefined
    void draft.load(id)
  },
  { immediate: true },
)

// Groups of the same tenant only: a copy must not carry grants across tenants.
const sameTenant = computed(() => {
  const mine = groups.value.find((g) => g.id === current.value)
  return groups.value.filter((g) => (g.sys_client_id ?? null) === (mine?.sys_client_id ?? null))
})
async function loadGroups() {
  try {
    const result = await api<{ rows: GroupOption[] }>('/data/sys_groups?page_size=100&sort=id')
    groups.value = result?.rows ?? []
  } catch {
    groups.value = []
  }
}
function switchGroup(id: number) {
  if (id === current.value) return
  confirmDiscard(draft.dirty.value, () => {
    current.value = id
    editing.value = undefined
    void draft.load(id)
  })
}
async function copy() {
  if (!copySource.value) return
  try {
    const count = await draft.copyFrom(copySource.value)
    copyOpen.value = false
    Message.success(count ? `已复制 ${count} 项权限到草稿，点“提交”后生效` : '两组权限没有差异')
  } catch (e) {
    error.value = (e as Error).message
  }
}

const chips: { key: Chip; label: string }[] = [
  { key: 'all', label: '全部' },
  { key: 'granted', label: '已授权' },
  { key: 'ungranted', label: '未授权' },
  { key: 'scoped', label: '有范围条件' },
  { key: 'changed', label: '已修改' },
]
const title = computed(() => {
  const s = selection.value
  const row = matrix.value?.rows.find(
    (r) =>
      r.subsystem_id === s.subsystem && (s.category === undefined || r.category_id === s.category),
  )
  if (!row) return '全部目录'
  return s.category === undefined ? row.subsystem : `${row.subsystem} / ${row.category}`
})
const modifiedAt = computed(() => {
  const last = matrix.value?.last_modified
  if (!last?.at) return ''
  const d = new Date(last.at)
  const p = (n: number) => String(n).padStart(2, '0')
  const text = Number.isNaN(d.getTime())
    ? last.at
    : `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
  return `上次修改 ${text}${last.actor ? ' 由 ' + last.actor : ''}`
})
const changedNames = computed(() => {
  const names = draft.changedRows.value.map((r) => r.label)
  return names.length > 3 ? names.slice(0, 3).join('、') + ' 等' : names.join('、')
})

function selectNode(node: { subsystem?: number; category?: number }) {
  selection.value = node
  drawer.value = false
}
function toggleNode(node: { subsystem?: number; category?: number }, checked: boolean) {
  draft.toggle(draft.nodeRows(node), 31, checked)
}
async function editRange(row: Grant) {
  error.value = ''
  try {
    fields.value = row.table
      ? ((await api<Model>(`/meta/${row.table}`))?.fields ?? []).filter((f) => f.physical)
      : []
    editing.value = row
  } catch (e) {
    error.value = (e as Error).message
  }
}
function keepRange(scope: Scope, description: string, policy: RelationPolicy) {
  if (editing.value) draft.setScope(editing.value, scope, description, policy)
  editing.value = undefined
}
function requestClose() {
  if (!busy.value) confirmDiscard(draft.dirty.value, () => emit('close'))
}
defineExpose({ requestClose })
async function submit() {
  if (await draft.submit(current.value)) Message.success('保存成功，已生效')
}
</script>
<template>
  <section class="b-matrix" aria-label="组权限设置">
    <header class="b-matrix-head">
      <div class="b-matrix-title">
        <h2>
          配置权限
          <a-tag size="small">{{ matrix?.name }}</a-tag>
        </h2>
        <div class="b-matrix-sub">
          说明：{{ matrix?.description }}
          <template v-if="memberCount !== undefined">· 成员 {{ memberCount }} 人</template>
          <template v-if="modifiedAt">· {{ modifiedAt }}</template>
        </div>
      </div>
      <div class="b-matrix-switch">
        <label>
          权限组
          <a-select
            :model-value="current"
            :style="{ width: '180px' }"
            :disabled="busy"
            aria-label="权限组"
            @change="(v) => switchGroup(v as number)"
          >
            <a-option v-for="g in sameTenant" :key="g.id" :value="g.id">{{ g.name }}</a-option>
          </a-select>
        </label>
        <a-button @click="copyOpen = true">复制其他组的权限</a-button>
        <a-button type="text" aria-label="关闭" @click="requestClose">关闭</a-button>
      </div>
    </header>
    <div class="b-matrix-filter">
      <a-input
        v-model="search"
        allow-clear
        placeholder="搜索表或目录，如：发送短信、SYS_NOTICE2"
        :input-attrs="{ 'aria-label': '搜索表或目录' }"
        :style="{ width: '280px' }"
      />
      <a-button v-if="narrow" @click="drawer = true">目录</a-button>
      <button
        v-for="item in chips"
        :key="item.key"
        type="button"
        class="b-chip"
        :class="{ active: chip === item.key }"
        @click="chip = item.key"
      >
        {{ item.label }} {{ counts[item.key] }}
      </button>
      <span class="b-matrix-hint">
        勾选写、提交、反提交或导出时自动勾选读；取消读会清除该行全部权限
      </span>
    </div>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <div class="b-matrix-main">
      <PermissionTree
        v-if="!narrow"
        class="b-matrix-tree"
        :tree="draft.tree.value"
        :selection="selection"
        :total="counts.all"
        :granted="counts.granted"
        :node-rows="draft.nodeRows"
        @select="selectNode"
        @toggle="toggleNode"
      />
      <a-drawer
        v-else
        :visible="drawer"
        placement="left"
        title="目录"
        :footer="false"
        @cancel="drawer = false"
      >
        <PermissionTree
          :tree="draft.tree.value"
          :selection="selection"
          :total="counts.all"
          :granted="counts.granted"
          :node-rows="draft.nodeRows"
          @select="selectNode"
          @toggle="toggleNode"
        />
      </a-drawer>
      <div class="b-matrix-content">
        <div class="b-matrix-summary">
          <strong>{{ title }}</strong>
          {{ visible.length }} 张表 · 已授权 {{ visible.filter((r) => r.permission > 0).length }} ·
          有范围条件 {{ visible.filter(hasScope).length }}
        </div>
        <PermissionGrid
          :rows="visible"
          :changed="changed"
          :editing="editing?.directory_id"
          :summary="draft.summary"
          :scoped="hasScope"
          @toggle="(rows, mask, checked) => draft.toggle(rows, mask, checked)"
          @range="editRange"
        />
        <p class="b-matrix-note">
          提示：子系统、表类别和列标题上的复选框作用于当前列表中的全部表；搜索或筛选后只作用于筛选结果。
        </p>
      </div>
      <ScopePanel
        v-if="editing"
        :key="editing.directory_id"
        :row="editing"
        :fields="fields"
        @cancel="editing = undefined"
        @confirm="keepRange"
      />
    </div>
    <footer class="b-matrix-bar">
      <span v-if="changed.size" class="b-matrix-dirty">
        已修改 {{ changed.size }} 张表：{{ changedNames }}
        <a-button type="text" size="small" @click="draft.undo()">撤销全部修改</a-button>
      </span>
      <span v-else class="b-matrix-hint">没有未提交的修改</span>
      <span class="b-matrix-actions">
        <span class="b-matrix-hint">提交后立即生效，并记入审计日志</span>
        <a-button @click="requestClose">取消</a-button>
        <a-button type="primary" :disabled="!changed.size" :loading="busy" @click="submit">
          {{ changed.size ? `提交（${changed.size}）` : '提交' }}
        </a-button>
      </span>
    </footer>
    <a-modal
      :visible="copyOpen"
      title="复制其他组的权限"
      width="var(--density-dialog-small)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @ok="copy"
      @cancel="copyOpen = false"
    >
      <a-select v-model="copySource" placeholder="选择权限组" aria-label="来源权限组">
        <a-option v-for="g in sameTenant.filter((x) => x.id !== current)" :key="g.id" :value="g.id">
          {{ g.name }}
        </a-option>
      </a-select>
      <p class="b-matrix-hint">只把与当前组不同的行写入草稿，点“提交”后生效。</p>
    </a-modal>
  </section>
</template>
<style scoped>
.b-matrix {
  position: relative;
  display: flex;
  flex-direction: column;
  height: min(840px, calc(100vh - 80px));
  background: var(--color-bg-2);
}
.b-matrix-head,
.b-matrix-filter,
.b-matrix-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--density-gap);
  padding: var(--density-gap);
}
.b-matrix-head {
  justify-content: space-between;
  border-bottom: 1px solid var(--color-border-2);
}
.b-matrix-title h2 {
  font-size: var(--density-title);
  margin: 0;
}
.b-matrix-sub,
.b-matrix-hint,
.b-matrix-note {
  color: var(--color-text-3);
}
.b-matrix-switch,
.b-matrix-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--density-gap);
}
.b-matrix-filter {
  border-bottom: 1px solid var(--color-border-2);
}
.b-matrix-filter .b-matrix-hint {
  margin-left: auto;
}
.b-chip {
  border: 1px solid var(--color-border-3);
  border-radius: 12px;
  background: var(--color-bg-2);
  color: var(--color-text-2);
  padding: 0 10px;
  cursor: pointer;
}
.b-chip.active {
  border-color: rgb(var(--primary-6));
  color: rgb(var(--primary-6));
  background: var(--color-primary-light-1);
}
.b-matrix-main {
  position: relative;
  flex: 1;
  display: flex;
  min-height: 0;
  overflow: hidden;
}
.b-matrix-tree {
  width: 260px;
  flex: none;
  overflow: auto;
  border-right: 1px solid var(--color-border-2);
}
.b-matrix-content {
  flex: 1;
  min-width: 0;
  overflow: auto;
  padding: var(--density-gap);
}
.b-matrix-summary {
  margin-bottom: var(--density-gap);
}
.b-matrix-bar {
  justify-content: space-between;
  border-top: 1px solid var(--color-border-2);
}
.b-matrix-dirty::before {
  content: '';
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: rgb(var(--orange-6));
  margin-right: 8px;
}
@media (max-width: 900px) {
  .b-matrix {
    height: calc(100vh - 80px);
  }
}
</style>
