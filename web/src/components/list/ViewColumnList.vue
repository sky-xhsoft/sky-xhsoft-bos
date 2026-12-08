<script setup lang="ts">
import { computed } from 'vue'
import { viewLists, type ViewTag, type ViewEntry } from '../../composables/useViewDefinition'
const props = defineProps<{
  kind: ViewTag
  entries: ViewEntry[]
  selected: number[]
  active: boolean
}>()
const title = computed(() => viewLists.find((list) => list.tag === props.kind)!.title)
const emit = defineEmits<{
  activate: []
  select: [indices: number[]]
  add: []
  remove: []
  move: [step: -1 | 1]
  edit: []
  reverse: []
}>()
function pick(event: Event) {
  emit(
    'select',
    [...(event.target as HTMLSelectElement).selectedOptions].map((option) => Number(option.value)),
  )
}
function text(kind: ViewTag, entry: ViewEntry) {
  return kind === 'o' ? `${entry.d}(${entry.t === false ? '降序' : '升序'})` : entry.d
}
</script>
<template>
  <div class="querydef-buttons">
    <button type="button" :aria-label="'添加到' + title" @click="emit('add')">&gt;</button>
    <button type="button" :aria-label="'从' + title + '移除'" @click="emit('remove')">&lt;</button>
    <button type="button" :aria-label="title + '上移'" @click="emit('move', -1)">↑</button>
    <button type="button" :aria-label="title + '下移'" @click="emit('move', 1)">↓</button>
    <button
      v-if="kind === 'o'"
      type="button"
      aria-label="反向排序"
      title="在排序字段列表上可选中多个字段，然后点击本按钮完成反向排序"
      @click="emit('reverse')"
    >
      ⇅
    </button>
  </div>
  <label class="querydef-list">
    {{ title }}
    <select
      multiple
      :size="18"
      :aria-label="title"
      :title="title"
      @focus="emit('activate')"
      @change="pick"
      @dblclick="emit('edit')"
    >
      <option
        v-for="(entry, index) in entries"
        :key="entry.c"
        :value="index"
        :selected="selected.includes(index)"
      >
        {{ text(kind, entry) }}
      </option>
    </select>
  </label>
</template>
<style scoped>
.querydef-buttons {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.querydef-buttons button {
  min-width: 26px;
  height: 22px;
  padding: 0 4px;
  border: 1px solid var(--color-border-3);
  background: var(--color-bg-2);
  cursor: pointer;
}
.querydef-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.querydef-list select {
  width: 100%;
  height: 340px;
  border: 1px solid var(--color-border-2);
}
</style>
