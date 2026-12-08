<script setup lang="ts">
// 子系统页面: the landing page of one subsystem. It shows the subsystem's 网页链接 (from its
// configuration) when one is set, and the subsystem's function groups with their lists and forms.
import { computed } from 'vue'
import type { MenuItem } from '../../api'
import { menuGroups, type Accordion, type ShellModule } from './navigation'

const props = defineProps<{ module: ShellModule; items: MenuItem[]; accordions: Accordion[] }>()

const groups = computed(() =>
  menuGroups(
    props.items.filter((item) => item.module === props.module.id),
    props.accordions,
  ),
)

// The app listens for this event and opens the table, as the sidebar and favorites do.
function open(table: string) {
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: table }))
}
</script>
<template>
  <section class="subsystem-page" :aria-label="`${module.name} 子系统页面`">
    <header class="subsystem-head">
      <div>
        <h1>{{ module.name }}</h1>
        <p>子系统</p>
      </div>
      <button type="button" class="subsystem-config" @click="open('sys_subsystem')">
        编辑子系统配置
      </button>
    </header>

    <section class="subsystem-card" aria-label="网页链接">
      <div class="subsystem-card-head">
        <strong>网页链接</strong>
        <span>{{ module.url ? '来自子系统配置' : '未配置' }}</span>
      </div>
      <div v-if="module.url" class="subsystem-link-row">
        <a :href="module.url" target="_blank" rel="noopener noreferrer">{{ module.url }}</a>
        <a class="subsystem-open" :href="module.url" target="_blank" rel="noopener noreferrer">
          在新窗口打开
        </a>
      </div>
      <p v-else class="subsystem-muted">
        该子系统还没有网页链接。在子系统配置中填写“网页链接”后，这里会显示打开入口。
      </p>
    </section>

    <div class="subsystem-groups">
      <p v-if="!groups.length" class="subsystem-muted">该子系统暂无可用的功能入口。</p>
      <section v-for="group in groups" :key="group.key" class="subsystem-card">
        <strong>{{ group.label }}</strong>
        <div class="subsystem-tiles">
          <template v-for="node in group.items" :key="node.key">
            <button
              v-if="node.item"
              type="button"
              class="subsystem-tile"
              @click="open(node.item.table)"
            >
              {{ node.label }}
            </button>
            <button
              v-for="child in node.children ?? []"
              :key="child.table"
              type="button"
              class="subsystem-tile"
              @click="open(child.table)"
            >
              {{ child.label }}
            </button>
          </template>
        </div>
      </section>
    </div>
  </section>
</template>
<style scoped>
.subsystem-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  padding: 4px 0;
  font-family: 'Noto Sans SC', Inter, 'PingFang SC', 'Microsoft YaHei', sans-serif;
}
.subsystem-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}
.subsystem-head h1 {
  margin: 0;
  font-size: 22px;
}
.subsystem-head p {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--color-text-3);
}
.subsystem-config {
  padding: 4px 12px;
  border: 1px solid var(--color-primary-6);
  border-radius: 3px;
  background: var(--color-bg-2);
  color: var(--color-primary-6);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.subsystem-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px 16px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-2);
}
.subsystem-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 14px;
}
.subsystem-card-head span,
.subsystem-muted {
  font-size: 12px;
  color: var(--color-text-3);
}
.subsystem-link-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 14px;
}
.subsystem-link-row a {
  overflow-wrap: anywhere;
  color: var(--color-primary-6);
}
.subsystem-open {
  padding: 4px 12px;
  border: 1px solid var(--color-primary-6);
  border-radius: 3px;
  white-space: nowrap;
}
.subsystem-groups {
  display: grid;
  gap: 12px;
}
.subsystem-tiles {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.subsystem-tile {
  padding: 6px 12px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-1);
  color: var(--color-text-1);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.subsystem-tile:hover {
  border-color: var(--color-primary-6);
  color: var(--color-primary-6);
}
</style>
