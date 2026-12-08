<script setup lang="ts">
import { permissionState, type Grant, type Selection } from './usePermissionDraft'

interface Category {
  id: number
  label: string
  granted: number
  total: number
}
interface Subsystem extends Category {
  categories: Category[]
}
const props = defineProps<{
  tree: Subsystem[]
  selection: Selection
  total: number
  granted: number
  nodeRows: (node: Selection) => Grant[]
}>()
const emit = defineEmits<{
  select: [node: Selection]
  toggle: [node: Selection, checked: boolean]
}>()
function state(node: Selection) {
  return permissionState(props.nodeRows(node), 31)
}
function active(node: Selection) {
  return props.selection.subsystem === node.subsystem && props.selection.category === node.category
}
function change(node: Selection, event: Event) {
  emit('toggle', node, (event.target as HTMLInputElement).checked)
}
</script>
<template>
  <nav class="b-ptree" aria-label="目录树">
    <div class="b-ptree-title">子系统 / 表类别</div>
    <div class="b-ptree-node" :class="{ active: active({}) }">
      <input
        type="checkbox"
        aria-label="全部目录 全选"
        v-bind="state({})"
        @change="change({}, $event)"
      />
      <button type="button" class="b-ptree-name" @click="emit('select', {})">全部目录</button>
      <span class="b-ptree-count">{{ granted }}/{{ total }}</span>
    </div>
    <template v-for="s in tree" :key="s.id">
      <div class="b-ptree-node" :class="{ active: active({ subsystem: s.id }) }">
        <input
          type="checkbox"
          :aria-label="s.label + ' 全选'"
          v-bind="state({ subsystem: s.id })"
          @change="change({ subsystem: s.id }, $event)"
        />
        <button type="button" class="b-ptree-name" @click="emit('select', { subsystem: s.id })">
          {{ s.label }}
        </button>
        <span class="b-ptree-count">{{ s.granted }}/{{ s.total }}</span>
      </div>
      <div
        v-for="c in s.categories"
        :key="c.id"
        class="b-ptree-node b-ptree-child"
        :class="{ active: active({ subsystem: s.id, category: c.id }) }"
      >
        <input
          type="checkbox"
          :aria-label="s.label + ' / ' + c.label + ' 全选'"
          v-bind="state({ subsystem: s.id, category: c.id })"
          @change="change({ subsystem: s.id, category: c.id }, $event)"
        />
        <button
          type="button"
          class="b-ptree-name"
          @click="emit('select', { subsystem: s.id, category: c.id })"
        >
          {{ c.label }}
        </button>
        <span class="b-ptree-count">{{ c.granted }}/{{ c.total }}</span>
      </div>
    </template>
  </nav>
</template>
<style scoped>
.b-ptree {
  padding: var(--density-gap);
}
.b-ptree-title {
  color: var(--color-text-3);
  margin-bottom: var(--density-small);
}
.b-ptree-node {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border-radius: 2px;
}
.b-ptree-child {
  padding-left: 28px;
}
.b-ptree-node.active {
  background: var(--color-primary-light-2);
}
.b-ptree-name {
  flex: 1;
  text-align: left;
  border: 0;
  background: none;
  color: var(--color-text-1);
  cursor: pointer;
  padding: 2px 0;
}
.b-ptree-count {
  color: var(--color-text-3);
  font-variant-numeric: tabular-nums;
}
input {
  accent-color: rgb(var(--primary-6));
  cursor: pointer;
}
</style>
