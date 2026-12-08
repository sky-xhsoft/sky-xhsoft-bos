<script setup lang="ts">
import ViewColumnTree from './ViewColumnTree.vue'
import ViewColumnList from './ViewColumnList.vue'
import ViewColumnEditDialog from './ViewColumnEditDialog.vue'
import ViewSaveDialog from './ViewSaveDialog.vue'
import { useViewDefinition } from '../../composables/useViewDefinition'
import { useViewColumnTree } from '../../composables/useViewColumnTree'
import { metadataDraftMessage } from '../../api/metadataDraft'
// Original querydef.jsp / querydef.js (查询模板定义, 900 x 500): a field tree on the left
// (reference columns expand into the referenced table), three list boxes — 列表显示字段,
// 条件过滤字段, 排序字段 — each with > < ↑ ↓, double-click to edit 字段引用 / 描述, and
// 保存 / 另存为... / 删除当前模板 / 关闭. Messages follow init_querydef_zh_CN.js.
import { nextTick, ref, watch } from 'vue'
import { Modal } from '@arco-design/web-vue'
import { api, type Layout, type Model } from '../../api'
import { Message } from '../common/messages'
const props = defineProps<{ visible: boolean; model: Model; initial?: Layout; create?: boolean }>()
const emit = defineEmits<{
  'update:visible': [value: boolean]
  saved: [id: number]
  closed: []
}>()

const {
  lists,
  qdf,
  template,
  defquery,
  current,
  picked,
  info,
  templates,
  say,
  load,
  setColumn,
  setCurrentList,
  addColumn,
  removeColumn,
  move,
  reverse,
  editOpen,
  edit,
  editColumn,
  saveColumn,
  complete,
  view,
} = useViewDefinition(
  () => props.model,
  () => props.initial,
)
const { tree, treeOpen, treeError, rows, loadTree, toggle } = useViewColumnTree(
  () => props.model.name,
  say,
)
const busy = ref(false)

/* Save / save as / delete (QueryListConfig_Save / _Delete). */
async function save() {
  if (qdf.value.id === 0) return openSaveDialog()
  if (!complete()) return
  const layout = props.model.layouts.find((l) => l.id === qdf.value.id)
  busy.value = true
  try {
    const result = await api<{ id: number }>(`/views/${props.model.name}`, 'POST', {
      mode: 'update',
      view: view(qdf.value.name, !!layout?.shared),
      expected: layout?.revision,
      system_default: defquery.value,
    })
    Message.success(qdf.value.id > 0 || defquery.value ? metadataDraftMessage : '操作完成')
    emit('saved', result.id)
  } catch (e) {
    Message.error((e as Error).message)
  } finally {
    busy.value = false
  }
}
const saveOpen = ref(false)
const newName = ref('')
const newShared = ref(false)
const saveDialog = ref<InstanceType<typeof ViewSaveDialog>>()
function openSaveDialog() {
  if (!complete()) return
  newName.value = (qdf.value.id === 0 ? 'DEFAULT' : qdf.value.name) + '#2'
  newShared.value = false
  saveOpen.value = true
  nextTick(() => saveDialog.value?.selectName())
}
async function saveNew() {
  const name = newName.value.trim()
  if (!name || name === 'DEFAULT') {
    Message.warning('名称不允许为空,或者是DEFAULT')
    return
  }
  saveOpen.value = false
  busy.value = true
  try {
    const result = await api<{ id: number }>(`/views/${props.model.name}`, 'POST', {
      mode: 'create',
      view: view(name, newShared.value),
      system_default: defquery.value && newShared.value,
    })
    Message.success(defquery.value && newShared.value ? metadataDraftMessage : '操作完成')
    qdf.value = { ...qdf.value, id: result.id, name }
    emit('saved', result.id)
    await nextTick()
    template.value = result.id
  } catch (e) {
    Message.error((e as Error).message)
  } finally {
    busy.value = false
  }
}
function del() {
  if (qdf.value.id === 0) {
    Message.warning('系统模板，禁止删除')
    return
  }
  Modal.confirm({
    title: '删除当前模板',
    content: '你确认要删除当前模板吗？',
    onOk: async () => {
      const layout = props.model.layouts.find((l) => l.id === qdf.value.id)
      try {
        await api(`/views/${props.model.name}`, 'POST', {
          mode: 'delete',
          view: layout,
          expected: layout?.revision,
        })
        close()
      } catch (e) {
        Message.error((e as Error).message)
        throw e
      }
    },
  })
}
/** 切换模板 (qd.changeSelection). */
function changeSelection(id: unknown) {
  load(props.model.layouts.find((l) => l.id === Number(id)))
}
function close() {
  emit('update:visible', false)
  emit('closed')
}

watch(
  () => props.visible,
  (visible) => {
    if (!visible) return
    load(props.initial)
    // 新增 (qlc.modify(-1)): start from the standard view, or the current one when the
    // table stores none; 保存 then asks for a name (另存为).
    if (props.create) qdf.value.id = 0
    tree.value = []
    loadTree()
  },
)
</script>
<template>
  <a-modal
    role="dialog"
    aria-modal="true"
    :visible="visible"
    title="查询模板定义"
    width="min(900px, calc(100vw - 24px))"
    :footer="false"
    :mask-closable="false"
    modal-class="querydef-modal"
    @cancel="close"
  >
    <div class="querydef-head">
      <span>当前表: {{ model.label }}</span>
      <label>
        切换模板:
        <select
          :value="template"
          aria-label="切换模板"
          @change="changeSelection(($event.target as HTMLSelectElement).value)"
        >
          <option v-for="l in templates" :key="l.id" :value="l.id">
            {{ l.id === 0 ? 'DEFAULT' : l.name }}
          </option>
          <option v-if="qdf.id === 0 && !templates.some((l) => l.id === 0)" :value="0">
            DEFAULT
          </option>
        </select>
      </label>
    </div>
    <div class="querydef-body">
      <ViewColumnTree
        v-model:expanded="treeOpen"
        :rows="rows"
        :error="treeError"
        :table-label="model.label"
        @toggle="toggle"
        @select="setColumn"
      />
      <div class="querydef-main">
        <label class="querydef-default">
          <input v-model="defquery" type="checkbox" />
          设为当前表的默认查询模板(用户若未定义自己的默认模板，将以此模板显示查询界面)
        </label>
        <div class="querydef-lists">
          <ViewColumnList
            v-for="list in lists"
            :key="list.tag"
            :kind="list.tag"
            :entries="qdf[list.tag]"
            :selected="picked[list.tag]"
            :active="current === list.tag"
            @activate="setCurrentList(list.tag)"
            @select="picked[list.tag] = $event"
            @add="addColumn(list.tag)"
            @remove="removeColumn(list.tag)"
            @move="move(list.tag, $event)"
            @edit="editColumn(list.tag)"
            @reverse="reverse"
          />
        </div>
        <div class="querydef-actions">
          <a-button :loading="busy" @click="save">保存</a-button>
          <a-button :disabled="busy" @click="openSaveDialog">另存为...</a-button>
          <a-button :disabled="busy" @click="del">删除当前模板</a-button>
          <a-button @click="close">关闭</a-button>
        </div>
        <div class="querydef-info" role="status">{{ info }}</div>
      </div>
    </div>
  </a-modal>
  <ViewColumnEditDialog
    :visible="editOpen"
    :column="edit"
    @confirm="saveColumn"
    @cancel="editOpen = false"
  />
  <ViewSaveDialog
    ref="saveDialog"
    v-model:name="newName"
    v-model:shared="newShared"
    :visible="saveOpen"
    @confirm="saveNew"
    @cancel="saveOpen = false"
  />
</template>
<style scoped>
.querydef-head {
  display: flex;
  gap: 32px;
  align-items: center;
  margin-bottom: 10px;
}
.querydef-head select {
  min-width: 140px;
  height: var(--density-control);
}
.querydef-body {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: 12px;
}
.querydef-default {
  display: block;
  margin-bottom: 8px;
}
.querydef-lists {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto minmax(0, 1fr) auto minmax(0, 1fr);
  gap: 6px;
  align-items: center;
}
.querydef-actions {
  display: flex;
  gap: 8px;
  margin-top: 12px;
}
.querydef-info {
  min-height: 20px;
  margin-top: 6px;
  color: var(--color-text-2);
}
@media (max-width: 700px) {
  .querydef-body,
  .querydef-lists {
    grid-template-columns: 1fr;
  }
}
</style>
