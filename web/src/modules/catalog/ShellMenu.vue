<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { MenuItem } from '../../api'
import MenuLabel from '../../components/common/MenuLabel'
import { menuGroups, searchMenu, type Accordion } from './navigation'
import TreeMenu from '../system/TreeMenu.vue'
import MenuActionDialog from '../portal/MenuActionDialog.vue'
import { menuAction, type ActionEntry } from '../portal/menuActions'
import { userOptions } from '../system/options'
const props = defineProps<{
  menu: MenuItem[]
  accordions: Accordion[]
  module: number
  user: number
  active: string
  home: boolean
  favorites: { table: string; label: string }[]
}>()
const emit = defineEmits<{ navigate: [item: MenuItem]; favorite: [table: string]; action: [] }>()
const search = ref('')
const matches = computed(() => searchMenu(props.menu, search.value))
const groups = computed(() =>
  menuGroups(
    props.menu.filter((m) => m.module === props.module),
    props.accordions.filter((a) => a.module === undefined || a.module === props.module),
  ),
)
const selectedAction = ref<ActionEntry>()
function activate(item: MenuItem) {
  const action = menuAction(item)
  if (action) {
    selectedAction.value = action
    emit('action')
  } else emit('navigate', item)
}
const open = ref<string[]>([])
const groupKeys = computed(() => groups.value.map((g) => g.key))
function activeGroup() {
  return groups.value.find((g) =>
    g.items.some(
      (n) => n.item?.table === props.active || n.children?.some((i) => i.table === props.active),
    ),
  )?.key
}
function accordionKeys(keys: string[], preferred?: string) {
  const current = preferred ?? keys.find((k) => groupKeys.value.includes(k))
  return keys.filter((k) => !groupKeys.value.includes(k) || k === current)
}
const key = computed(() => `xhsky-b-expanded:${props.user}:${props.module}`)
function restore() {
  const allowed = [
    ...(userOptions.values.FAV_SHOW === 'Y' ? ['favorites'] : []),
    ...groups.value.flatMap((g) => [
      ...g.aliases,
      ...g.items.filter((i) => i.children).map((i) => i.key),
    ]),
  ]
  const defaults = accordionKeys(allowed, activeGroup() ?? groupKeys.value[0])
  try {
    const saved = JSON.parse(sessionStorage.getItem(key.value) ?? 'null') as
      | {
          open?: unknown
          favoriteDefault?: string
        }
      | string[]
      | null
    const keys = Array.isArray(saved) ? saved : saved?.open
    open.value = Array.isArray(keys)
      ? keys.filter((v) => typeof v === 'string' && (v === 'favorites' || allowed.includes(v)))
      : defaults
    open.value = accordionKeys([
      ...new Set(open.value.map((k) => groups.value.find((g) => g.aliases.includes(k))?.key ?? k)),
    ])
    const previous = Array.isArray(saved) ? 'Y' : saved?.favoriteDefault
    if (previous && previous !== userOptions.values.FAV_SHOW)
      open.value =
        userOptions.values.FAV_SHOW === 'Y'
          ? [...new Set([...open.value, 'favorites'])]
          : open.value.filter((v) => v !== 'favorites')
  } catch {
    open.value = defaults
  }
}
function remember(keys: string[]) {
  const newlyOpened = keys.find((k) => groupKeys.value.includes(k) && !open.value.includes(k))
  keys = accordionKeys(keys, newlyOpened)
  open.value = keys
  try {
    sessionStorage.setItem(
      key.value,
      JSON.stringify({ open: keys, favoriteDefault: userOptions.values.FAV_SHOW }),
    )
  } catch {
    /* Keep in-memory expansion when storage is unavailable. */
  }
}
function toggle(key: string, expanded: boolean) {
  remember(expanded ? [...new Set([...open.value, key])] : open.value.filter((k) => k !== key))
}
watch([key, groups], restore, { immediate: true })
watch(
  () => props.active,
  () => {
    const group = activeGroup()
    if (group && !props.home) toggle(group, true)
  },
)
watch(
  () => userOptions.values.FAV_SHOW,
  (value) => toggle('favorites', value === 'Y'),
)
</script>
<template>
  <a-input
    v-model="search"
    class="menu-search"
    :input-attrs="{ 'aria-label': '查找菜单' }"
    placeholder="名称 / 表名 / 快捷码"
    allow-clear
  />
  <nav v-if="search.trim()" class="menu-search-results" aria-label="菜单搜索结果">
    <button
      v-for="item in matches"
      :key="`${item.module}-${item.category_id}-${item.table}`"
      :data-table="item.table"
      :disabled="!!menuAction(item) && !menuAction(item)!.action.enabled"
      @click="activate(item)"
    >
      <MenuLabel :icon="menuAction(item) ? '⚙' : '▤'" :image="item.icon" :label="item.label" />
    </button>
    <div v-if="!matches.length" class="sidebar-empty">未找到菜单</div>
  </nav>
  <TreeMenu
    v-else-if="groups.length && userOptions.values.ISTREE === 'Y'"
    class="f-tree-menu"
    :groups="groups"
    :favorites="favorites"
    :selected="home ? '' : active"
    :open="open"
    @toggle="toggle"
    @navigate="activate"
    @favorite="emit('favorite', $event)"
  />
  <a-menu
    v-else-if="groups.length"
    :selected-keys="home ? [] : [active]"
    :open-keys="open"
    @update:open-keys="remember"
  >
    <a-sub-menu
      key="favorites"
      title="我的收藏夹"
      :class="{ 'shell-group-open': open.includes('favorites') }"
      class="shell-group"
    >
      <a-menu-item
        v-for="f in favorites"
        :key="'favorite-' + f.table"
        role="menuitem"
        @click="emit('favorite', f.table)"
      >
        <MenuLabel icon="☆" :label="f.label" />
      </a-menu-item>
      <div v-if="!favorites.length" class="favorite-empty">在列表页点击收藏夹添加</div>
    </a-sub-menu>
    <a-sub-menu
      v-for="group in groups"
      :key="group.key"
      :title="group.label"
      class="shell-group"
      :class="{ 'shell-group-open': open.includes(group.key) }"
    >
      <template #title>
        <span :data-menu-group="group.key" :data-menu-groups="group.aliases.join(' ')">
          {{ group.label }}
        </span>
      </template>
      <template v-for="node in group.items" :key="node.key">
        <a-sub-menu v-if="node.children" :key="node.key" :title="node.label">
          <a-menu-item
            v-for="item in node.children"
            :key="item.table"
            :data-table="item.table"
            role="menuitem"
            @click="activate(item)"
          >
            <button
              v-if="menuAction(item)"
              class="f-action-leaf"
              :disabled="!menuAction(item)!.action.enabled"
              :title="menuAction(item)!.action.reason || item.label"
              @click.stop="activate(item)"
            >
              <span class="menu-icon" aria-hidden="true">⚙</span>
              {{ item.label }}
            </button>
            <MenuLabel v-else icon="▤" :image="item.icon" :label="item.label" />
          </a-menu-item>
          <div v-if="!node.children.length" class="favorite-empty">暂无可用菜单</div>
        </a-sub-menu>
        <a-menu-item
          v-else-if="node.item"
          :key="node.item.table"
          :data-table="node.item.table"
          role="menuitem"
          @click="activate(node.item)"
        >
          <button
            v-if="menuAction(node.item)"
            class="f-action-leaf"
            :disabled="!menuAction(node.item)!.action.enabled"
            :title="menuAction(node.item)!.action.reason || node.label"
            @click.stop="activate(node.item)"
          >
            <span class="menu-icon" aria-hidden="true">⚙</span>
            {{ node.label }}
          </button>
          <MenuLabel v-else icon="▤" :image="node.item.icon" :label="node.label" />
        </a-menu-item>
      </template>
    </a-sub-menu>
  </a-menu>
  <div v-else class="sidebar-empty">此模块暂无已发布菜单</div>
  <MenuActionDialog
    v-if="selectedAction"
    :key="selectedAction.table"
    :entry="selectedAction"
    @close="selectedAction = undefined"
  />
</template>

<style scoped>
.menu-search {
  margin: var(--density-small) var(--density-gap);
  width: calc(100% - 2 * var(--density-gap));
  flex-shrink: 0;
}
.menu-search-results {
  overflow: auto;
  min-height: 0;
}
.menu-search-results button {
  display: block;
  width: 100%;
  min-height: var(--density-menu);
  padding: var(--density-small) var(--density-gap);
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.menu-search-results button:hover {
  background: var(--color-fill-2);
}
.f-tree-menu {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.f-action-leaf {
  background: none;
  border: 0;
  padding: 0;
  color: inherit;
  font: inherit;
  cursor: pointer;
  text-align: left;
  max-width: calc(100% - 48px);
  vertical-align: middle;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.f-action-leaf:disabled {
  cursor: default;
  opacity: 0.5;
}
</style>
