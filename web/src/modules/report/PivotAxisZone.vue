<script setup lang="ts">
import type { PivotAxis } from './reportPivot'

defineProps<{
  axis: PivotAxis
  label: string
  empty: boolean
  active: boolean
  insertAtEnd: boolean
}>()
</script>

<template>
  <div
    class="pivot-axis"
    :class="{ 'drop-axis': active }"
    :data-pivot-drop="axis"
    :data-testid="'pivot-' + axis"
    :aria-label="label"
  >
    <span class="axis-title">{{ label }}</span>
    <div class="axis-fields">
      <slot />
      <span class="axis-end" :class="{ 'pivot-insertion': insertAtEnd }">
        {{ empty ? '拖入字段' : '' }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.pivot-axis {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 37px;
  padding: 3px 7px;
  background: var(--color-primary-light-1);
}
.pivot-axis[data-pivot-drop='pages'] {
  background: var(--color-bg-2);
}
.axis-title {
  flex: none;
  color: var(--color-text-2);
  font-size: 12px;
  font-weight: 600;
}
.axis-fields {
  display: flex;
  align-items: center;
  flex: 1;
  gap: 5px;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: thin;
  padding: 2px 3px;
}
.axis-end {
  position: relative;
  flex: 1 0 6px;
  min-height: 25px;
  padding-left: 4px;
  line-height: 25px;
  color: var(--color-text-3);
  font-size: 12px;
  font-weight: 400;
}
.drop-axis {
  background: var(--color-primary-light-2) !important;
  box-shadow: inset 0 0 0 1px rgb(var(--primary-5));
}
.axis-end.pivot-insertion::before,
.axis-fields :deep(.pivot-insertion)::before {
  position: absolute;
  z-index: 1;
  inset: 0 auto 0 -3px;
  width: 3px;
  background: rgb(var(--primary-6));
  border-radius: var(--border-radius-small);
  content: '';
}
.axis-end.pivot-insertion::before {
  left: 0;
}
</style>
