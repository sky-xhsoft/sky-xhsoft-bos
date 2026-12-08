<script setup lang="ts">
import PageHeader from '../../components/common/PageHeader.vue'
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { Message } from '../../components/common/messages'
import { api, type Row } from '../../api'
import DataPage from '../../views/DataPage.vue'
import PortalObject from './PortalObject.vue'
import PortalBlockList from './PortalBlockList.vue'
import { portalLink } from './links'
import {
  heightOptions,
  heightPx,
  portalBlockComponent,
  portalLayoutItems,
  resetPortalLayout,
  savePortalLayout,
  widthLabel,
  type PortalBlock,
  type PortalLayoutItem,
} from './portalLayout'
interface Portal {
  id: string
  title: string
  table: string
  columns: { key: string; label: string }[]
  rows: { id: string; values: Record<string, unknown> }[]
  total: number
  page: number
  page_size: number
  data: Record<string, unknown>
  ui: Record<string, unknown>
  object_ui: Record<string, unknown>
  warnings: string[]
  // A portal made of blocks (X3) carries blocks instead of a single list.
  blocks?: PortalBlock[]
  block_catalog?: PortalBlock[]
  layout?: PortalLayoutItem[]
}
const props = defineProps<{ portalId?: number | string }>()
const bindings = ref<{ id: number; title: string }[]>([])
const selected = ref<number | string | undefined>(props.portalId)
const portal = ref<Portal>()
const managing = ref(false)
const blocked = computed(() => !!portal.value?.blocks)
const pageTitle = computed(() => (portal.value?.blocks ? portal.value.title : '门户'))
const managementPage = ref<InstanceType<typeof DataPage>>()
const sourcePage = ref<InstanceType<typeof DataPage>>()
function closeManagement() {
  managementPage.value?.requestClose(() => {
    managing.value = false
    void loadBindings()
  })
}
function closeSource() {
  sourcePage.value?.requestClose(() => {
    fullList.value = false
  })
}
const loading = ref(false)
const error = ref('')
const search = ref('')
const page = ref(1)
const objectID = ref<number>()
const objectTable = ref('')
const objectConfig = ref<Record<string, unknown>>({})
// Personal block layout: the draft is the order, sizes and visibility being
// edited; each change is saved to the reader's account at once and rolled back
// if the save fails.
const editing = ref(false)
const paletteOpen = ref(false)
const saving = ref(false)
const draft = ref<PortalLayoutItem[]>([])
const versions = ref<Record<string, number>>({})
const blockRefs = new Map<string, unknown>()
const catalog = computed(() => portal.value?.block_catalog ?? [])
const shownKeys = computed(() => draft.value.filter((item) => item.visible).map((item) => item.key))
const draftItem = (key: string) => draft.value.find((item) => item.key === key)
const span = (width: number) => Math.min(Math.max(Number(width) || 12, 1), 12)

function toggleEditing() {
  if (!editing.value) draft.value = portalLayoutItems(catalog.value, portal.value?.layout)
  editing.value = !editing.value
}
async function persist(next: PortalLayoutItem[]) {
  const previous = draft.value
  draft.value = next
  saving.value = true
  try {
    await savePortalLayout(selected.value!, {
      components: next,
      previous: portal.value?.layout ?? null,
    })
  } catch (e) {
    draft.value = previous
    Message.error((e as Error).message)
    return
  } finally {
    saving.value = false
  }
  await load()
}
function toggleBlock(key: string, on: boolean) {
  void persist(draft.value.map((item) => (item.key === key ? { ...item, visible: on } : item)))
}
function moveBlock(key: string, delta: number) {
  const next = [...draft.value]
  const index = next.findIndex((item) => item.key === key)
  const target = index + delta
  if (index < 0 || target < 0 || target >= next.length) return
  ;[next[index], next[target]] = [next[target]!, next[index]!]
  void persist(next)
}
function setPreset(key: string, field: 'height' | 'width', value: string | number) {
  void persist(
    draft.value.map((item) =>
      item.key === key ? { ...item, [field]: field === 'width' ? Number(value) : value } : item,
    ),
  )
}
async function restore() {
  saving.value = true
  try {
    await resetPortalLayout(selected.value!, portal.value?.layout ?? null)
  } catch (e) {
    Message.error((e as Error).message)
    return
  } finally {
    saving.value = false
  }
  await load()
}
function setBlockRef(key: string, el: unknown) {
  if (el) blockRefs.set(key, el)
  else blockRefs.delete(key)
}
// Reloads the portal: a component that exposes refresh reloads in place (the
// inbox keeps its page and selection), any other component is remounted and
// list blocks are read again.
async function refresh() {
  const remount = { ...versions.value }
  for (const block of portal.value?.blocks ?? []) {
    const el = blockRefs.get(block.key) as { refresh?: () => Promise<void> } | undefined
    if (typeof el?.refresh === 'function') await el.refresh()
    else remount[block.key] = (remount[block.key] ?? 0) + 1
  }
  versions.value = remount
  await load()
}
const fullTable = ref('')
const fullLabel = ref('')
const shownColumns = computed(
  () => portal.value?.columns.slice(0, Number(portal.value.ui.columncount) || 1) ?? [],
)
const lengths = computed(() =>
  String(portal.value?.ui.columnlengths ?? '')
    .split(',')
    .map(Number),
)
async function loadBindings() {
  if (loading.value) return
  if (props.portalId) return load()
  // Keep the old rows inactive from the first request through the content refresh.
  // Otherwise the loading mask can appear between a row's pointerdown and pointerup.
  loading.value = true
  error.value = ''
  try {
    const data = await api<{ rows: { id: number; title: string }[] }>('/a/portal')
    bindings.value = data.rows
    if (!data.rows.some((row) => row.id === selected.value)) {
      selected.value = data.rows[0]?.id
      page.value = 1
      search.value = ''
    }
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}
async function load() {
  if (!selected.value) {
    portal.value = undefined
    return
  }
  loading.value = true
  error.value = ''
  try {
    portal.value = await api<Portal>(
      `/a/portal/${selected.value}?page=${page.value}&search=${encodeURIComponent(search.value)}`,
    )
  } catch (e) {
    portal.value = undefined
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}
function choose() {
  page.value = 1
  search.value = ''
  load()
}
function turn(value: number) {
  page.value = value
  load()
}
function query() {
  page.value = 1
  load()
}
function text(row: Record<string, unknown>, key: string, index: number) {
  const value = String(row[key + '__label'] ?? row[key] ?? '')
  const max = lengths.value[index] || lengths.value[0]
  return max > 0 && [...value].length > max ? [...value].slice(0, max).join('') + '…' : value
}
async function navigate(raw: string, id?: number) {
  if (!portal.value || loading.value) return
  await openLink(portal.value, raw, id)
}
// Opens a portal link of one list (the portal's own, or a list block's).
async function openLink(
  list: Pick<Portal, 'table' | 'object_ui' | 'data'>,
  raw: string,
  id?: number,
) {
  const link = portalLink(
    raw,
    list.table,
    id,
    String(list.object_ui.tableparamname ?? 'table'),
    String(list.object_ui.pkparamname ?? 'id'),
  )
  if (link.kind === 'unsupported') {
    Message.warning('此旧链接尚未适配，请维护为受管对象链接或HTTP(S)地址')
    return
  }
  if (link.kind === 'external') {
    window.open(link.url, list.data.maintarget === '_self' ? '_self' : '_blank', 'noopener')
    return
  }
  let table = link.table
  try {
    if (/^\d+$/.test(table)) {
      const row = await api<Row>(`/data/sys_table/${table}`)
      table = String(row.name).toLowerCase()
    }
    const meta = await api<{ label: string }>(`/meta/${table}`)
    if (link.kind === 'object') {
      objectTable.value = table
      objectID.value = link.id
      objectConfig.value = list.object_ui
    } else {
      fullTable.value = table
      fullLabel.value = meta.label
      fullList.value = true
    }
  } catch (e) {
    Message.error((e as Error).message)
  }
}
function openBlockRow(block: PortalBlock, id: number) {
  if (block.list) void openLink(block.list, String(block.list.data.mainurl ?? ''), id)
}
function openBlockSource(block: PortalBlock) {
  if (block.list) void openLink(block.list, '')
}
function openRow(id: number) {
  if (portal.value) navigate(String(portal.value.data.mainurl ?? ''), id)
}
function more() {
  if (!portal.value) return
  const raw = String(portal.value.ui.moreurl ?? '')
  if (raw) navigate(raw)
  else turn(page.value + 1)
}
const fullList = ref(false)
onMounted(() => {
  loadBindings()
  window.addEventListener('a-portal-refresh', load)
})
onUnmounted(() => window.removeEventListener('a-portal-refresh', load))
</script>
<template>
  <div class="portal-page">
    <PageHeader :title="pageTitle">
      <a-select
        v-if="!portalId && !blocked"
        v-model="selected"
        :disabled="loading"
        aria-label="门户组件"
        class="portal-select"
        :options="bindings.map((row) => ({ value: row.id, label: row.title || String(row.id) }))"
        @change="choose"
      />
      <a-button :loading="loading" @click="blocked ? refresh() : loadBindings()">刷新门户</a-button>
      <template v-if="blocked">
        <a-button :disabled="saving || !!error" @click="restore">恢复默认</a-button>
        <a-button v-if="catalog.length" :disabled="!!error" @click="paletteOpen = true">
          添加区块
        </a-button>
        <a-button v-if="catalog.length" type="primary" :disabled="!!error" @click="toggleEditing">
          {{ editing ? '完成编辑' : '编辑布局' }}
        </a-button>
      </template>
      <a-button v-if="!portalId && !blocked" @click="managing = true">维护门户组件</a-button>
    </PageHeader>
    <p v-if="editing" class="portal-edit-hint">
      编辑模式：可以调整区块顺序、高度、宽度或隐藏区块，修改会保存到当前用户的账号中，换设备也一样。
    </p>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-empty v-if="!selected" description="尚无门户组件，请先维护配置并建立门户组件" />
    <div v-if="portal?.blocks" class="portal-block-grid">
      <section
        v-for="block in portal.blocks"
        :key="block.key + ':' + (versions[block.key] ?? 0)"
        class="portal-block"
        :class="{ editing, full: span(block.width) >= 12 }"
        :style="{ gridColumn: 'span ' + span(block.width) }"
        :aria-label="block.title"
      >
        <div v-if="editing" class="portal-block-tools">
          <a-select
            :model-value="draftItem(block.key)?.height"
            size="mini"
            :aria-label="`${block.title} 高度`"
            :disabled="saving"
            :options="
              heightOptions
                .filter((option) => block.allowed_sizes.heights.includes(option.value))
                .map((option) => ({ value: option.value, label: option.label }))
            "
            @change="setPreset(block.key, 'height', $event as string)"
          />
          <a-select
            :model-value="draftItem(block.key)?.width"
            size="mini"
            :aria-label="`${block.title} 宽度`"
            :disabled="saving"
            :options="
              block.allowed_sizes.widths.map((width) => ({
                value: width,
                label: widthLabel(width),
              }))
            "
            @change="setPreset(block.key, 'width', $event as number)"
          />
          <a-button
            size="mini"
            :aria-label="`${block.title} 上移`"
            :disabled="saving"
            @click="moveBlock(block.key, -1)"
          >
            ↑
          </a-button>
          <a-button
            size="mini"
            :aria-label="`${block.title} 下移`"
            :disabled="saving"
            @click="moveBlock(block.key, 1)"
          >
            ↓
          </a-button>
          <a-button
            size="mini"
            status="danger"
            :aria-label="`${block.title} 隐藏`"
            :disabled="saving"
            @click="toggleBlock(block.key, false)"
          >
            隐藏
          </a-button>
        </div>
        <div class="portal-block-body" :style="{ height: heightPx(block.height) + 'px' }">
          <template v-if="block.kind === 'component'">
            <component
              :is="portalBlockComponent(block.component_key)"
              v-if="portalBlockComponent(block.component_key)"
              :ref="(el) => setBlockRef(block.key, el)"
              :label="block.title"
              :row-limit="block.row_limit"
            />
            <a-alert v-else type="warning" role="alert">
              区块组件 {{ block.component_key }} 未在前端注册表登记
            </a-alert>
          </template>
          <PortalBlockList
            v-else-if="block.available && block.list"
            :list="block.list"
            :row-limit="block.row_limit"
            @open="openBlockRow(block, $event)"
            @more="openBlockSource(block)"
          />
          <a-alert v-else type="warning">没有查看此区块数据的权限</a-alert>
        </div>
      </section>
      <p v-if="!portal.blocks.length" class="portal-block-empty">
        门户没有显示中的区块，点击"编辑布局"后用"添加区块"选择要显示的内容。
      </p>
    </div>
    <a-drawer
      v-if="blocked"
      v-model:visible="paletteOpen"
      title="添加区块"
      :width="340"
      :footer="false"
      unmount-on-close
    >
      <ul class="portal-palette">
        <li v-for="block in catalog" :key="block.key" class="portal-palette-item">
          <a-checkbox
            :model-value="shownKeys.includes(block.key)"
            :disabled="!block.available || saving"
            @change="toggleBlock(block.key, $event === true)"
          >
            {{ block.title }}
          </a-checkbox>
          <span v-if="!block.available" class="portal-block-meta">没有查看权限</span>
        </li>
      </ul>
      <p class="portal-block-meta">布局保存在服务端，按用户保存。</p>
    </a-drawer>
    <a-spin v-else :loading="loading" style="width: 100%">
      <section
        v-if="portal"
        class="portal-card"
        :inert="loading"
        :class="{
          dotred: portal.ui.cssclass === 'dotred',
          borderless: portal.ui.cssclass === 'noborder-table',
        }"
        :data-style="portal.ui.liststyle"
      >
        <h2 v-if="portal.ui.showtitle === 'Y'" class="portal-title">{{ portal.title }}</h2>
        <a-alert v-for="warning in portal.warnings" :key="warning" type="warning">
          {{ warning }}
        </a-alert>
        <form
          v-if="portal.ui.searchbox === 'TOP' || portal.ui.searchbox === 'BOTH'"
          class="portal-search"
          @submit.prevent="query"
        >
          <a-input
            v-model="search"
            :input-attrs="{ 'aria-label': '门户搜索' }"
            placeholder="搜索内容"
          />
          <a-button html-type="submit">查找</a-button>
        </form>
        <div v-if="portal.ui.liststyle === 'TABLE'" class="portal-table-scroll">
          <table class="portal-table">
            <thead>
              <tr>
                <th v-for="column in shownColumns" :key="column.key">{{ column.label }}</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in portal.rows" :key="row.id">
                <td
                  v-for="(column, index) in shownColumns"
                  :key="column.key"
                  :title="String(row.values[column.key] ?? '')"
                >
                  {{ text(row.values, column.key, index) }}
                </td>
                <td>
                  <a-button type="text" :disabled="loading" @click="openRow(Number(row.id))">
                    打开
                  </a-button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <ul
          v-else
          class="portal-list"
          :style="{
            gridTemplateColumns:
              'repeat(' + Math.min(Number(portal.ui.columncount) || 1, 4) + ',minmax(0,1fr))',
          }"
        >
          <li v-for="row in portal.rows" :key="row.id">
            <button class="portal-link" :disabled="loading" @click="openRow(Number(row.id))">
              <span v-for="(column, index) in shownColumns" :key="column.key">
                {{ text(row.values, column.key, index) }}
              </span>
            </button>
          </li>
        </ul>
        <a-empty v-if="!portal.rows.length" description="没有符合条件的数据" />
        <form v-if="portal.ui.searchbox === 'BOTH'" class="portal-search" @submit.prevent="query">
          <a-input v-model="search" :input-attrs="{ 'aria-label': '门户底部搜索' }" />
          <a-button html-type="submit">查找</a-button>
        </form>
        <div class="portal-card-footer">
          <a-button type="text" @click="navigate('')">查看来源列表</a-button>
          <a-pagination
            v-if="portal.ui.morestyle === 'BAR'"
            :current="page"
            :total="portal.total"
            :page-size="portal.page_size"
            @change="turn"
          />
          <div
            v-if="portal.ui.morestyle === 'TEXT_LEFT' || portal.ui.morestyle === 'TEXT_RIGHT'"
            :style="{ textAlign: portal.ui.morestyle === 'TEXT_RIGHT' ? 'right' : 'left' }"
          >
            <a-button type="text" :disabled="page * portal.page_size >= portal.total" @click="more">
              更多
            </a-button>
          </div>
          <p>共 {{ portal.total }} 条 · 每页 {{ portal.page_size }} 条</p>
        </div>
      </section>
    </a-spin>
    <PortalObject
      v-if="portal && objectID"
      :id="objectID"
      :key="objectTable + '-' + objectID"
      :table="objectTable"
      :config="objectConfig"
      @close="objectID = undefined"
      @saved="load"
    />
    <a-modal
      :visible="managing"
      title="维护门户组件"
      width="var(--density-dialog-large)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      modal-class="a-portal-management"
      @cancel="closeManagement"
    >
      <DataPage
        v-if="managing"
        ref="managementPage"
        table="sys_portal"
        label="门户组件"
        generic-list
      />
      <template #footer>
        <div class="dialog-actions"><a-button @click="closeManagement">关闭</a-button></div>
      </template>
    </a-modal>
    <a-modal
      :visible="fullList"
      :title="portal?.title"
      modal-class="a-portal-source"
      width="var(--density-dialog-large)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @cancel="closeSource"
    >
      <DataPage
        v-if="fullList && fullTable"
        ref="sourcePage"
        :table="fullTable"
        :label="fullLabel"
        generic-list
      />
      <template #footer>
        <div class="dialog-actions"><a-button @click="closeSource">关闭</a-button></div>
      </template>
    </a-modal>
  </div>
</template>
<style scoped>
.portal-block-grid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 12px;
  align-items: start;
  margin-top: var(--density-gap);
}
.portal-block {
  position: relative;
  min-width: 0;
}
.portal-block.editing {
  outline: 1px dashed var(--color-primary-6);
  outline-offset: 4px;
  border-radius: 3px;
}
.portal-block-tools {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 4px;
  margin-bottom: 6px;
}
.portal-block-tools :deep(.arco-select) {
  width: 88px;
}
.portal-block-body {
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  background: var(--color-bg-2);
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius);
  padding: var(--density-gap);
}
.portal-block-body > * {
  flex: 1 1 auto;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
}
.portal-edit-hint {
  margin: 0;
  padding: 8px 12px;
  border-radius: 3px;
  background: var(--color-primary-light-1);
  font-size: 12px;
  color: var(--color-primary-6);
}
.portal-block-empty {
  grid-column: 1 / -1;
  margin: 0;
  padding: 24px;
  text-align: center;
  color: var(--color-text-3);
  border: 1px dashed var(--color-border-3);
  border-radius: 3px;
}
.portal-palette {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0 0 12px;
  padding: 0;
  list-style: none;
}
.portal-palette-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
}
.portal-block-meta {
  font-size: 12px;
  color: var(--color-text-3);
}
.portal-card {
  padding: var(--density-gap);
  background: white;
  border: 1px solid #e5e6eb;
  border-radius: var(--density-radius);
  margin-top: var(--density-gap);
}
.portal-search {
  display: flex;
  gap: var(--density-gap);
  max-width: 520px;
  margin: var(--density-gap) 0;
}
.portal-table-scroll {
  overflow: auto;
}
.portal-table {
  border-collapse: collapse;
  width: 100%;
}
.portal-table th,
.portal-table td {
  padding: var(--density-gap);
  border-bottom: 1px solid #e5e6eb;
  text-align: left;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.portal-list {
  display: grid;
  gap: var(--density-gap);
  padding-left: 22px;
}
.portal-link {
  color: #165dff;
  background: none;
  border: 0;
  cursor: pointer;
  text-align: left;
}
.portal-link span {
  display: block;
  padding: 3px;
}
.dotred li::marker {
  color: #f53f3f;
}
.borderless td,
.borderless th {
  border: 0;
}
.portal-title {
  font-size: 20px;
}
@media (max-width: 900px) {
  .portal-block {
    grid-column: 1 / -1 !important;
  }
}
@media (max-width: 640px) {
  .portal-card {
    padding: var(--density-gap);
  }
  .portal-list {
    grid-template-columns: minmax(0, 1fr) !important;
  }
  .portal-search {
    flex-direction: column;
  }
}
</style>
