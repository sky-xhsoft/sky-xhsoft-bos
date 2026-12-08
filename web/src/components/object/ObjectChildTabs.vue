<script setup lang="ts">
import { ref, watch, defineAsyncComponent, useId } from 'vue'
import { sectionKeydown } from '../../composables/useRecordSections'
import { Message } from '../common/messages'
import type { Model, ParentRecord, Tab } from '../../api'
import { resolveExtension } from '../../views/extensions'
const DataTable = defineAsyncComponent(() => import('../list/DataTable.vue'))
const OneToOneChild = defineAsyncComponent(() => import('./OneToOneChild.vue'))
const props = defineProps<{
  tabs: Tab[]
  parent?: ParentRecord
  readonly?: boolean
  parentWritable?: boolean
  activeSection?: string
  counts?: Record<string, number>
}>()
const panelID = useId()
const sections = ref<HTMLElement>()
const tables = ref<InstanceType<typeof DataTable>[]>([])
const objects = ref<InstanceType<typeof OneToOneChild>[]>([])
const hasListDirty = () => tables.value.some((table) => table.hasDirty())
const hasDirty = () => hasListDirty() || objects.value.some((object) => object.hasDirty())
async function validateObjects() {
  for (const object of objects.value) if (!(await object.validate())) return false
  return true
}
async function saveObjects() {
  for (const object of objects.value) if (!(await object.save())) return false
  return true
}
function revealActiveTab() {
  const nav = sections.value
  const selected = nav?.querySelector<HTMLElement>('[aria-selected="true"]')
  if (!nav || !selected) return
  const bounds = nav.getBoundingClientRect()
  const tab = selected.getBoundingClientRect()
  if (tab.left < bounds.left) nav.scrollLeft -= bounds.left - tab.left
  else if (tab.right > bounds.right) nav.scrollLeft += tab.right - bounds.right
}
function changeTab(key: string | number) {
  if (String(key) === activeTab.value) return
  if (hasDirty()) {
    Message.warning('请先保存或取消子表修改')
    revealActiveTab()
    return
  }
  activeTab.value = String(key)
}
const activeTab = defineModel<string>({ required: true })
// Keep an activated panel mounted when the fields/logs hide it, so drafts survive.
// A standalone panel has no default selection until its section is actually opened.
const activated = ref(false)
watch(
  [() => props.activeSection, () => props.tabs],
  ([key]) => {
    if (!props.tabs.some((tab) => tab.table === activeTab.value)) activated.value = false
    if (key !== undefined) {
      if (!props.tabs.some((tab) => tab.table === key)) return
      changeTab(key)
    } else if (!props.tabs.some((tab) => tab.table === activeTab.value)) {
      activeTab.value = props.tabs[0]?.table ?? ''
    }
    activated.value = true
  },
  { immediate: true },
)
defineExpose({ hasDirty, hasListDirty, validateObjects, saveObjects })
const emit = defineEmits<{
  open: [table: string, id: number | null, parent: ParentRecord]
  jump: [table: string, id: number]
  loaded: [table: string, unfilteredTotal?: number]
}>()
</script>
<template>
  <section
    v-if="tabs.length"
    class="child-card"
    :class="activeSection ? 'child-card-standalone' : 'child-card-inline'"
    :aria-label="activeSection ? '关联表' : '内嵌关联表'"
  >
    <nav
      v-if="!activeSection"
      ref="sections"
      class="child-sections"
      role="tablist"
      aria-label="内嵌关联表页签"
      @keydown="sectionKeydown"
    >
      <button
        v-for="child in tabs"
        :id="`${panelID}-tab-${child.table}`"
        :key="child.table"
        type="button"
        class="arco-tabs-tab"
        role="tab"
        :aria-selected="activeTab === child.table"
        :aria-controls="`${panelID}-panel-${child.table}`"
        :tabindex="activeTab === child.table ? 0 : -1"
        @click="changeTab(child.table)"
      >
        {{ child.label }} ({{ counts?.[child.table] ?? '—' }})
      </button>
    </nav>
    <template v-for="child in tabs" :key="child.table">
      <div
        v-if="activated && activeTab === child.table"
        :id="`${panelID}-panel-${child.table}`"
        :role="activeSection ? undefined : 'tabpanel'"
        :aria-labelledby="activeSection ? undefined : `${panelID}-tab-${child.table}`"
      >
        <component
          :is="
            resolveExtension(
              { ui: { child: child.component || '' } } as unknown as Model,
              'child',
            ) || OneToOneChild
          "
          v-if="parent && child.assoc === '1'"
          ref="objects"
          :key="parent.id + '-' + child.table"
          :relation="child"
          :parent="parent"
          :readonly="readonly || parentWritable === false"
          @jump="(table: string, id: number) => emit('jump', table, id)"
          @loaded="emit('loaded', child.table, $event)"
        />
        <DataTable
          v-else-if="parent"
          ref="tables"
          :key="parent.id + '-' + child.table"
          :table="child.table"
          :relation="child"
          :readonly="readonly"
          :parent="parent"
          compact
          @open="emit('open', child.table, $event, parent)"
          @jump="(table, id) => emit('jump', table, id)"
          @loaded="emit('loaded', child.table, $event)"
        />
        <a-alert v-else class="child-unsaved">请先保存对象，再维护关联表</a-alert>
      </div>
    </template>
  </section>
</template>

<style scoped>
.child-card-inline {
  margin-top: var(--density-gap);
}
.child-sections {
  display: flex;
  gap: var(--density-gap);
  overflow-x: auto;
  margin-bottom: var(--density-gap);
  border-bottom: 1px solid var(--border);
}
.child-sections > button {
  flex: none;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  padding: var(--density-gap) var(--density-small);
  font: inherit;
  cursor: pointer;
  color: var(--color-text-2);
}
.child-sections > button[aria-selected='true'] {
  border-bottom-color: rgb(var(--primary-6));
  color: rgb(var(--primary-6));
}
.child-sections > button:focus-visible {
  outline: 1px solid rgb(var(--primary-6));
  outline-offset: -2px;
}
.child-unsaved {
  margin: var(--density-gap);
}
</style>
