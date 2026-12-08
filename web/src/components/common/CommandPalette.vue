<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { IconApps, IconCode, IconFile, IconHome, IconSearch } from '@arco-design/web-vue/es/icon'
import type { MenuItem, NavigationTarget } from '../../api'

export interface CommandPaletteModule {
  id: number
  name: string
  app_key?: string
  home_target?: NavigationTarget
}

export type CommandPaletteTarget =
  | { kind: 'home'; label: string }
  | { kind: 'module'; moduleId: number; label: string; target?: NavigationTarget }
  | { kind: 'menu'; item: MenuItem; table: string; label: string; module: number }

interface PaletteEntry {
  key: string
  kind: 'home' | 'studio' | 'module' | 'menu'
  title: string
  subtitle: string
  badge: string
  searchFields: string[]
  exactAlias?: string
  module?: CommandPaletteModule
  menuItem?: MenuItem
}

const props = withDefaults(
  defineProps<{
    open?: boolean
    modules?: readonly CommandPaletteModule[]
    menuItems?: readonly MenuItem[]
    canStudio?: boolean
  }>(),
  {
    open: undefined,
    modules: () => [],
    menuItems: () => [],
    canStudio: false,
  },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  navigate: [target: CommandPaletteTarget]
  openStudio: []
}>()

const internalOpen = ref(Boolean(props.open))
const query = ref('')
const activeIndex = ref(0)
const inputRef = ref<HTMLInputElement>()
const listRef = ref<HTMLElement>()

watch(
  () => props.open,
  (value) => {
    if (value !== undefined) internalOpen.value = value
  },
)

const isOpen = computed(() => (props.open !== undefined ? props.open : internalOpen.value))

function setOpen(value: boolean) {
  internalOpen.value = value
  emit('update:open', value)
}

watch(isOpen, async (opened) => {
  if (opened) {
    query.value = ''
    activeIndex.value = 0
    await nextTick()
    inputRef.value?.focus()
  }
})

const moduleNameMap = computed(() => {
  const map = new Map<number, string>()
  for (const mod of props.modules) map.set(mod.id, mod.name)
  return map
})

const allEntries = computed<PaletteEntry[]>(() => {
  const entries: PaletteEntry[] = [
    {
      key: 'cmd:home',
      kind: 'home',
      title: '工作首页',
      subtitle: '返回默认工作台首页',
      badge: '快捷命令',
      searchFields: ['工作首页', 'home', 'shouye', 'gzsy'],
    },
  ]

  if (props.canStudio) {
    entries.push({
      key: 'cmd:studio',
      kind: 'studio',
      title: '进入 Studio',
      subtitle: '打开应用与元数据配置工作室',
      badge: '快捷命令',
      searchFields: ['进入 Studio', 'studio', '配置', '设计器'],
    })
  }

  for (const mod of props.modules) {
    entries.push({
      key: `mod:${mod.id}`,
      kind: 'module',
      title: mod.name,
      subtitle: mod.app_key ? `应用模块 · ${mod.app_key}` : '应用模块',
      badge: '模块',
      searchFields: [mod.name, mod.app_key ?? ''],
      module: mod,
    })
  }

  for (const item of props.menuItems) {
    const modName = moduleNameMap.value.get(item.module) || item.subsystem
    const pathParts = [modName, item.category?.trim()].filter(Boolean)
    const subtitle = pathParts.length ? `${pathParts.join(' / ')} · ${item.table}` : item.table
    entries.push({
      key: `menu:${item.module}:${item.table}:${item.label}`,
      kind: 'menu',
      title: item.label,
      subtitle,
      badge: item.aliasname ? item.aliasname : '表单',
      searchFields: [
        item.label,
        item.table,
        item.aliasname ?? '',
        modName ?? '',
        item.category ?? '',
      ],
      exactAlias: item.aliasname?.toLowerCase(),
      menuItem: item,
    })
  }

  return entries
})

function fuzzySubsequenceScore(text: string, needle: string): number {
  let ti = 0
  let ni = 0
  let consecutive = 0
  let maxConsecutive = 0
  while (ti < text.length && ni < needle.length) {
    if (text[ti] === needle[ni]) {
      ni++
      consecutive++
      if (consecutive > maxConsecutive) maxConsecutive = consecutive
    } else {
      consecutive = 0
    }
    ti++
  }
  if (ni < needle.length) return 0
  return 10 + maxConsecutive * 2 - Math.min(9, Math.floor((text.length - needle.length) / 4))
}

function scoreEntry(entry: PaletteEntry, rawQuery: string): number {
  const q = rawQuery.trim().toLowerCase()
  if (!q) return 1

  if (entry.exactAlias && entry.exactAlias === q) return 100
  if (entry.exactAlias && entry.exactAlias.startsWith(q)) return 85

  const titleLower = entry.title.toLowerCase()
  if (titleLower === q) return 95
  if (titleLower.startsWith(q)) return 80
  if (titleLower.includes(q)) return 65

  let best = 0
  for (const field of entry.searchFields) {
    const f = field.trim().toLowerCase()
    if (!f) continue
    if (f === q) best = Math.max(best, 75)
    else if (f.startsWith(q)) best = Math.max(best, 60)
    else if (f.includes(q)) best = Math.max(best, 45)
    else {
      const sub = fuzzySubsequenceScore(f, q)
      if (sub > 0) best = Math.max(best, sub)
    }
  }
  return best
}

const filteredEntries = computed<PaletteEntry[]>(() => {
  const q = query.value.trim()
  if (!q) return allEntries.value.slice(0, 60)
  return allEntries.value
    .map((entry) => ({ entry, score: scoreEntry(entry, q) }))
    .filter((row) => row.score > 0)
    .sort((a, b) => b.score - a.score)
    .map((row) => row.entry)
})

watch(filteredEntries, (entries) => {
  if (!entries.length) {
    activeIndex.value = -1
  } else if (activeIndex.value < 0 || activeIndex.value >= entries.length) {
    activeIndex.value = 0
  }
})

watch(query, () => {
  activeIndex.value = filteredEntries.value.length ? 0 : -1
})

function scrollActiveIntoView() {
  void nextTick(() => {
    const el = listRef.value?.querySelector<HTMLElement>('[aria-selected="true"]')
    el?.scrollIntoView?.({ block: 'nearest' })
  })
}

function selectEntry(entry: PaletteEntry) {
  setOpen(false)
  if (entry.kind === 'home') {
    emit('navigate', { kind: 'home', label: entry.title })
  } else if (entry.kind === 'studio') {
    emit('openStudio')
  } else if (entry.kind === 'module' && entry.module) {
    emit('navigate', {
      kind: 'module',
      moduleId: entry.module.id,
      label: entry.module.name,
      target: entry.module.home_target,
    })
  } else if (entry.kind === 'menu' && entry.menuItem) {
    emit('navigate', {
      kind: 'menu',
      item: entry.menuItem,
      table: entry.menuItem.table,
      label: entry.menuItem.label,
      module: entry.menuItem.module,
    })
  }
}

function moveSelection(delta: number) {
  const total = filteredEntries.value.length
  if (!total) return
  if (activeIndex.value < 0) {
    activeIndex.value = delta > 0 ? 0 : total - 1
  } else {
    activeIndex.value = (activeIndex.value + delta + total) % total
  }
  scrollActiveIntoView()
}

function handleInputKeydown(event: KeyboardEvent) {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveSelection(1)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveSelection(-1)
  } else if (event.key === 'Enter') {
    const entry = filteredEntries.value[activeIndex.value]
    if (entry) {
      event.preventDefault()
      selectEntry(entry)
    }
  } else if (event.key === 'Escape') {
    event.preventDefault()
    setOpen(false)
  }
}

function handleGlobalKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    setOpen(!isOpen.value)
    return
  }
  if (isOpen.value && event.key === 'Escape') {
    event.preventDefault()
    setOpen(false)
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleGlobalKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleGlobalKeydown)
})
</script>

<template>
  <div
    v-if="isOpen"
    class="command-palette-backdrop"
    role="presentation"
    @mousedown.self="setOpen(false)"
  >
    <section class="command-palette" role="dialog" aria-modal="true" aria-label="全局命令面板">
      <div class="command-palette-search">
        <IconSearch class="command-palette-search-icon" aria-hidden="true" />
        <input
          ref="inputRef"
          v-model="query"
          type="text"
          class="command-palette-input"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded="true"
          aria-controls="command-palette-listbox"
          aria-label="搜索命令与已授权菜单"
          placeholder="搜索已授权菜单、模块或快捷命令…"
          @keydown="handleInputKeydown"
        />
        <kbd class="command-palette-kbd">ESC</kbd>
      </div>

      <ul
        id="command-palette-listbox"
        ref="listRef"
        class="command-palette-list"
        role="listbox"
        aria-label="命令搜索结果"
      >
        <li
          v-for="(entry, index) in filteredEntries"
          :key="entry.key"
          role="option"
          :aria-selected="index === activeIndex"
          :class="['command-palette-item', { active: index === activeIndex }]"
          @mouseenter="activeIndex = index"
          @click="selectEntry(entry)"
        >
          <span class="command-palette-item-icon" aria-hidden="true">
            <IconHome v-if="entry.kind === 'home'" />
            <IconCode v-else-if="entry.kind === 'studio'" />
            <IconApps v-else-if="entry.kind === 'module'" />
            <IconFile v-else />
          </span>
          <span class="command-palette-item-body">
            <span class="command-palette-item-title">{{ entry.title }}</span>
            <span class="command-palette-item-sub">{{ entry.subtitle }}</span>
          </span>
          <span class="command-palette-item-badge">{{ entry.badge }}</span>
        </li>
        <li v-if="!filteredEntries.length" class="command-palette-empty">
          未找到匹配的已授权菜单或命令
        </li>
      </ul>

      <footer class="command-palette-footer">
        <span>
          <kbd>↑</kbd>
          <kbd>↓</kbd>
          选择
        </span>
        <span>
          <kbd>↵</kbd>
          打开
        </span>
        <span>
          <kbd>ESC</kbd>
          关闭
        </span>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.command-palette-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: min(12vh, 96px) 16px 16px;
  background: rgb(15 23 42 / 36%);
  backdrop-filter: blur(2px);
}

.command-palette {
  width: min(560px, 100%);
  background: var(--color-bg-popup, #fff);
  border: 1px solid var(--color-border-2, #e5e6eb);
  border-radius: 8px;
  box-shadow: 0 16px 40px rgb(0 0 0 / 18%);
  overflow: hidden;
  color: var(--color-text-1, #1d2129);
}

.command-palette-search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--color-border-2, #e5e6eb);
}

.command-palette-search-icon {
  flex: none;
  font-size: 16px;
  color: var(--color-text-3, #86909c);
}

.command-palette-input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--color-text-1, #1d2129);
  font-size: 14px;
  line-height: 22px;
}

.command-palette-input::placeholder {
  color: var(--color-text-3, #86909c);
}

.command-palette-kbd,
.command-palette-footer kbd {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 1px 5px;
  border: 1px solid var(--color-border-2, #e5e6eb);
  border-radius: 3px;
  background: var(--color-fill-2, #f2f3f5);
  color: var(--color-text-3, #86909c);
  font-size: 11px;
  font-family: inherit;
  line-height: 16px;
}

.command-palette-list {
  max-height: min(56vh, 380px);
  margin: 0;
  padding: 6px;
  overflow-y: auto;
  list-style: none;
}

.command-palette-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 5px;
  cursor: pointer;
}

.command-palette-item.active,
.command-palette-item:hover {
  background: var(--color-primary-light-1, #e8f3ff);
}

.command-palette-item-icon {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 4px;
  background: var(--color-fill-2, #f2f3f5);
  color: var(--color-text-2, #4e5969);
  font-size: 14px;
}

.command-palette-item.active .command-palette-item-icon {
  background: rgb(var(--primary-6, 22 93 255));
  color: #fff;
}

.command-palette-item-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.command-palette-item-title {
  font-size: 13px;
  font-weight: 500;
  line-height: 18px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.command-palette-item-sub {
  font-size: 11px;
  line-height: 16px;
  color: var(--color-text-3, #86909c);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.command-palette-item-badge {
  flex: none;
  padding: 1px 6px;
  border-radius: 3px;
  background: var(--color-fill-2, #f2f3f5);
  color: var(--color-text-2, #4e5969);
  font-size: 11px;
  line-height: 16px;
}

.command-palette-empty {
  padding: 28px 12px;
  text-align: center;
  color: var(--color-text-3, #86909c);
  font-size: 12px;
}

.command-palette-footer {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 6px 14px;
  border-top: 1px solid var(--color-border-2, #e5e6eb);
  background: var(--color-fill-1, #f7f8fa);
  color: var(--color-text-3, #86909c);
  font-size: 11px;
}

.command-palette-footer span {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
</style>
