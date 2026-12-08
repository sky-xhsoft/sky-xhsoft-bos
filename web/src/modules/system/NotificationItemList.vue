<script setup lang="ts">
import type { NotificationItem } from './notificationTypes'

defineProps<{
  items: readonly NotificationItem[]
  formatTime: (time: string) => string
  full?: boolean
}>()
const emit = defineEmits<{ open: [item: NotificationItem] }>()
</script>
<template>
  <ul :class="['notification-list', { 'notification-list-full': full }]">
    <li v-for="item in items" :key="item.key">
      <button
        type="button"
        :class="['notification-item', item.tone, { unread: item.unread }]"
        @click="emit('open', item)"
      >
        <span class="notification-dot" aria-hidden="true"></span>
        <span class="notification-body">
          <span class="notification-title">{{ item.title }}</span>
          <span class="notification-summary">{{ item.summary }}</span>
          <span class="notification-meta">
            <template v-if="item.actor">{{ item.actor }} ·</template>
            {{ formatTime(item.time) }}
          </span>
        </span>
      </button>
    </li>
  </ul>
</template>
<style scoped>
.notification-list {
  max-height: 380px;
  margin: 0;
  padding: 4px 0;
  overflow-y: auto;
  list-style: none;
}
.notification-list-full {
  max-height: min(60vh, 560px);
}
.notification-item {
  display: flex;
  gap: 10px;
  width: 100%;
  padding: 10px 16px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
  font: inherit;
}
.notification-item:hover,
.notification-item:focus-visible {
  background: var(--color-fill-2);
  outline: none;
}
.notification-dot {
  flex: none;
  width: 8px;
  height: 8px;
  margin-top: 7px;
  border-radius: 50%;
  background: transparent;
}
.notification-item.unread .notification-dot {
  background: rgb(var(--primary-6));
}
.notification-item.unread.danger .notification-dot {
  background: rgb(var(--danger-6));
}
.notification-item.unread.success .notification-dot {
  background: rgb(var(--success-6));
}
.notification-item.unread.warning .notification-dot {
  background: rgb(var(--warning-6));
}
.notification-body {
  display: grid;
  gap: 2px;
  min-width: 0;
}
.notification-title {
  color: var(--color-text-1);
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.notification-item:not(.unread) .notification-title {
  font-weight: 400;
  color: var(--color-text-2);
}
.notification-summary {
  color: var(--color-text-2);
  font-size: 13px;
  line-height: 1.5;
}
.notification-item.danger .notification-summary {
  color: rgb(var(--danger-6));
}
.notification-meta {
  color: var(--color-text-3);
  font-size: 12px;
}
</style>
