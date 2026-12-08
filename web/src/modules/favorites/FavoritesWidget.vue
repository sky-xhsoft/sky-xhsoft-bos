<script setup lang="ts">
// 收藏夹 as a portal component block (key favorites): the signed-in user's
// favourite tables, the same list the sidebar shows.
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api'

// The title is the portal block's title.
const props = withDefaults(defineProps<{ label?: string; rowLimit?: number }>(), {
  label: '',
  rowLimit: 0,
})
const items = ref<{ table: string; label: string }[]>([])
const shown = computed(() => (props.rowLimit ? items.value.slice(0, props.rowLimit) : items.value))
const loading = ref(false)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    items.value = await api<{ table: string; label: string }[]>('/favorites')
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)
// A portal page reloads this component block through this.
defineExpose({ refresh: load })

// The app listens for this event and opens the table, as the sidebar and favorites list do.
function open(table: string) {
  window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: table }))
}
</script>
<template>
  <section class="home-favorites" aria-label="收藏夹列表">
    <header class="home-widget-head">
      <h2>{{ label }}</h2>
      <span class="home-widget-count">{{ items.length }} 个</span>
    </header>
    <div class="home-data">
      <p v-if="error" class="home-widget-error" role="alert">{{ error }}</p>
      <p v-else-if="!loading && !items.length" class="home-widget-empty">在列表页点击收藏夹添加</p>
      <ul v-else class="home-favorites-list">
        <li v-for="item in shown" :key="item.table">
          <button type="button" class="home-fav-link" @click="open(item.table)">
            {{ item.label }}
          </button>
          <span class="home-widget-meta">{{ item.table }}</span>
        </li>
      </ul>
    </div>
  </section>
</template>
<style scoped>
.home-favorites {
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
  min-height: 0;
  padding: var(--density-gap);
  border: 1px solid var(--color-border-2);
  border-radius: var(--density-radius);
  background: var(--color-bg-2);
}
.home-widget-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.home-widget-head h2 {
  margin: 0;
  font-size: 16px;
}
.home-widget-count,
.home-widget-meta,
.home-widget-empty {
  font-size: 12px;
  color: var(--color-text-3);
}
.home-widget-error {
  margin: 0;
  color: rgb(var(--danger-6));
  font-size: 13px;
}
.home-data {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0 10px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  display: flex;
  flex-direction: column;
}
.home-favorites-list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 13px;
}
.home-fav-link {
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary-6);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.home-fav-link:hover {
  text-decoration: underline;
}
.home-favorites-list li {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 0;
  border-bottom: 1px solid var(--color-border-1);
}
</style>
