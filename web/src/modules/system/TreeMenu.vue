<script setup lang="ts">
import type { MenuItem } from '../../api'
import MenuLabel from '../../components/common/MenuLabel'
import { menuGroups } from '../catalog/navigation'
const props = defineProps<{
  groups: ReturnType<typeof menuGroups>
  open: string[]
  favorites: { table: string; label: string }[]
  selected: string
}>()
const emit = defineEmits<{
  navigate: [item: MenuItem]
  favorite: [table: string]
  toggle: [key: string, expanded: boolean]
}>()
function toggled(key: string, event: Event) {
  const expanded = (event.target as HTMLDetailsElement).open
  if (props.open.includes(key) !== expanded) emit('toggle', key, expanded)
}
</script>
<template>
  <nav class="c-tree-menu" aria-label="树状菜单">
    <details :open="open.includes('favorites')" @toggle="toggled('favorites', $event)">
      <summary>我的收藏夹</summary>
      <button
        v-for="item in favorites"
        :key="item.table"
        :data-table="item.table"
        role="menuitem"
        @click="emit('favorite', item.table)"
      >
        ☆{{ item.label }}
      </button>
    </details>
    <details
      v-for="group in groups"
      :key="group.key"
      :open="open.includes(group.key)"
      @toggle="toggled(group.key, $event)"
    >
      <summary :data-menu-group="group.key" :data-menu-groups="group.aliases.join(' ')">
        {{ group.label }}
      </summary>
      <template v-for="node in group.items" :key="node.key">
        <details
          v-if="node.children"
          :open="open.includes(node.key)"
          @toggle="toggled(node.key, $event)"
        >
          <summary>{{ node.label }}</summary>
          <button
            v-for="item in node.children"
            :key="item.table"
            :data-table="item.table"
            role="menuitem"
            :aria-current="selected === item.table ? 'page' : undefined"
            @click="emit('navigate', item)"
          >
            <MenuLabel icon="▤" :image="item.icon" :label="item.label" />
          </button>
          <div v-if="!node.children.length" class="favorite-empty">暂无可用菜单</div>
        </details>
        <button
          v-else-if="node.item"
          :data-table="node.item.table"
          role="menuitem"
          :aria-current="selected === node.item.table ? 'page' : undefined"
          @click="emit('navigate', node.item)"
        >
          <MenuLabel icon="▤" :image="node.item.icon" :label="node.label" />
        </button>
      </template>
    </details>
  </nav>
</template>
<style scoped>
.c-tree-menu {
  padding: 8px 14px;
  color: #52647e;
}
.c-tree-menu :deep(.menu-icon) {
  margin-right: 0;
}
details {
  margin-bottom: 12px;
}
summary {
  cursor: pointer;
  font-size: 12px;
  padding: 12px 4px;
}
button {
  display: block;
  width: calc(100% - 10px);
  margin-left: 10px;
  padding: 12px 8px;
  text-align: left;
  border: 0;
  border-left: 1px solid #dfe7f2;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
button[aria-current] {
  background: #eef4ff;
  color: #165dff;
}
</style>
