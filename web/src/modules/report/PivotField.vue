<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { IconDown, IconDragDotVertical, IconFilter } from '@arco-design/web-vue/es/icon'
import PivotMemberFilter from './PivotMemberFilter.vue'
import { pivotAxes, type MemberSelection, type PivotAxis, type PivotSort } from './reportPivot'

const props = defineProps<{
  id: number
  run: string
  field: number
  label: string
  axis: PivotAxis
  catalog?: boolean
  selection?: MemberSelection
  sort?: PivotSort
  subtotal?: boolean
  earlier?: boolean
  later?: boolean
  allowed: (id: number, target: PivotAxis) => boolean
}>()
const emit = defineEmits<{
  change: [selection: MemberSelection]
  choice: [choice: string]
  start: [event: PointerEvent]
  update: [event: PointerEvent]
  finish: [event: PointerEvent]
  cancel: []
  step: [step: -1 | 1]
}>()

const visible = ref(false)
const trigger = ref<HTMLButtonElement>()
const menu = ref<HTMLElement>()
const hasGroups = computed(() => props.axis === 'rows' || props.axis === 'columns')
const memberMenu = computed(() => hasGroups.value || props.axis === 'pages')
const pageCaption = computed(() => {
  const filter = props.selection
  if (!filter) return '全部'
  if (!filter.exclude && filter.values.length === 1) {
    const member = filter.values[0]
    return member === null ? '(空值)' : member || '(空字符串)'
  }
  return '已筛选'
})
const menuLabel = computed(() => {
  if (props.catalog) return props.label + ' 移动'
  if (props.axis === 'pages') return props.label + '页筛选'
  return props.label + (memberMenu.value ? ' 成员筛选' : ' 字段菜单')
})

function close() {
  visible.value = false
  trigger.value?.focus()
}
function choose(choice: string) {
  close()
  emit('choice', choice)
}
function apply(selection: MemberSelection) {
  close()
  emit('change', selection)
}
async function openWithKeyboard(event: KeyboardEvent) {
  event.preventDefault()
  visible.value = true
  await nextTick()
  menu.value?.querySelector<HTMLElement>('input, button')?.focus()
}
function keyboard(event: KeyboardEvent) {
  if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault()
    emit('step', event.key === 'ArrowLeft' ? -1 : 1)
  } else if (event.key === 'Enter' || event.key === ' ') {
    void openWithKeyboard(event)
  }
}
</script>

<template>
  <div
    class="pivot-field"
    :class="{ catalog }"
    :data-dimension="label"
    :data-pivot-slot="catalog ? undefined : field"
    @contextmenu.prevent="visible = true"
  >
    <slot />
    <button
      type="button"
      class="field-handle"
      :aria-label="label + '，方向键调整顺序，回车打开菜单'"
      :title="label"
      @pointerdown="emit('start', $event)"
      @pointermove="emit('update', $event)"
      @pointerup="emit('finish', $event)"
      @pointercancel="emit('cancel')"
      @lostpointercapture="emit('cancel')"
      @keydown="keyboard"
    >
      <IconDragDotVertical aria-hidden="true" />
      <span>{{ label }}{{ field > 0 && axis === 'measures' && !catalog ? '（计数）' : '' }}</span>
    </button>
    <slot name="assignment" />
    <a-popover
      trigger="click"
      position="bl"
      :popup-visible="visible"
      @popup-visible-change="visible = $event"
    >
      <button
        ref="trigger"
        type="button"
        class="field-menu-trigger"
        :class="{ filtered: !!selection }"
        :aria-label="menuLabel"
        :aria-expanded="visible"
        :aria-description="selection ? '已筛选' : undefined"
        :title="selection ? menuLabel + '（已筛选）' : menuLabel"
        @keydown.down.enter.space="openWithKeyboard"
      >
        <span v-if="axis === 'pages' && !catalog">{{ pageCaption }}</span>
        <IconFilter v-if="selection" aria-hidden="true" />
        <IconDown v-else aria-hidden="true" />
      </button>
      <template #content>
        <div
          ref="menu"
          class="field-menu"
          :aria-label="label + (memberMenu && !catalog ? '成员' : '字段操作')"
          @keydown.esc.stop="close"
        >
          <div class="field-menu-title">{{ label }}</div>
          <PivotMemberFilter
            v-if="memberMenu && !catalog && visible"
            :id="id"
            :run="run"
            :field="field"
            :page="axis === 'pages'"
            :selection="selection"
            @change="apply"
          />
          <div v-if="hasGroups && !catalog" class="field-menu-actions">
            <a-button
              size="mini"
              type="text"
              :aria-pressed="sort?.measure === 0 && !sort.desc"
              @click="choose('asc')"
            >
              升序
            </a-button>
            <a-button
              size="mini"
              type="text"
              :aria-pressed="sort?.measure === 0 && sort.desc"
              @click="choose('desc')"
            >
              降序
            </a-button>
            <a-button size="mini" type="text" @click="choose('sort')">按度量排序</a-button>
            <a-button
              v-if="subtotal !== undefined"
              size="mini"
              type="text"
              :aria-pressed="subtotal"
              @click="choose('footer')"
            >
              {{ subtotal ? '隐藏字段小计' : '显示字段小计' }}
            </a-button>
          </div>
          <div class="field-menu-actions">
            <template v-for="target in pivotAxes" :key="target.key">
              <a-button
                v-if="target.key !== axis && allowed(field, target.key)"
                size="mini"
                type="text"
                @click="choose(target.key)"
              >
                {{ target.key === 'available' ? '移除字段' : '移到' + target.label }}
              </a-button>
            </template>
            <a-button v-if="earlier" size="mini" type="text" @click="choose('earlier')">
              前移
            </a-button>
            <a-button v-if="later" size="mini" type="text" @click="choose('later')">后移</a-button>
          </div>
        </div>
      </template>
    </a-popover>
  </div>
</template>

<style scoped>
.pivot-field {
  position: relative;
  display: inline-flex;
  flex: none;
  align-items: center;
  max-width: 100%;
  border: 1px solid var(--color-border-3);
  border-radius: var(--border-radius-small);
  background: var(--color-bg-2);
  color: var(--color-text-1);
  font-size: 12px;
  font-weight: 500;
}
.field-handle,
.field-menu-trigger {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  min-height: 25px;
  padding: 0 5px;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
}
.field-handle span,
.field-menu-trigger span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.field-menu-trigger span {
  max-width: 84px;
}
.field-handle :deep(svg),
.field-menu-trigger :deep(svg) {
  flex: none;
}
.field-handle {
  touch-action: none;
  user-select: none;
  cursor: grab;
}
.field-handle :deep(svg) {
  color: var(--color-text-3);
}
.field-menu-trigger {
  flex: none;
  justify-content: center;
  min-width: 23px;
  border-inline-start: 1px solid var(--color-border-2);
  color: var(--color-text-2);
  cursor: pointer;
}
.field-menu-trigger:hover,
.field-menu-trigger.filtered {
  background: var(--color-primary-light-1);
  color: rgb(var(--primary-6));
}
.field-handle:focus-visible,
.field-menu-trigger:focus-visible {
  outline: 2px solid rgb(var(--primary-6));
  outline-offset: -2px;
}
.catalog {
  display: flex;
  gap: 3px;
  padding-inline-start: 5px;
  border-color: transparent;
}
.catalog:hover {
  background: var(--color-fill-2);
}
.catalog .field-handle {
  flex: 1;
  text-align: left;
}
.catalog .field-menu-trigger {
  border-color: transparent;
}
.field-menu {
  width: min(256px, calc(100vw - 42px));
  color: var(--color-text-1);
}
.field-menu-title {
  margin-bottom: 7px;
  font-weight: 600;
}
.field-menu-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 3px;
  margin-top: 7px;
  padding-top: 5px;
  border-top: 1px solid var(--color-border-2);
}
@media (pointer: coarse) {
  .field-menu-trigger {
    min-width: 30px;
    min-height: 32px;
  }
}
</style>
