<script setup lang="ts">
// Original list query form (00-list): "◀ 查询条件 - 表名", every condition shown four per row,
// no buttons of its own (toolbar "查找" or Enter runs the query, pc.queryList).
// The first three rows show by default; “更多条件” opens the rest (user request 2026-11-13).
import { ref } from 'vue'
import { useConditionRows } from '../common/useConditionRows'
import type { Field } from '../../api'
import QueryCondition from '../common/QueryCondition.vue'
import { userOptions } from '../../modules/system/options'
import { updateDependentValues } from '../../modules/catalog/references'
const props = defineProps<{ conditions: Field[]; label?: string; loading: boolean }>()
const filters = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ search: []; jump: [table: string, id: number] }>()
// User option “查找框默认收缩” (SEARCH_SHOW).
const queryOpen = ref(userOptions.values.SEARCH_SHOW !== 'Y')
const formRef = ref<HTMLFormElement>()
const rows = useConditionRows(
  formRef,
  () => props.conditions.map((f) => f.key),
  () => filters.value,
  4,
)
</script>
<template>
  <section class="query-card" aria-label="查询条件">
    <div class="query-heading">
      <button
        type="button"
        class="query-toggle"
        :aria-expanded="queryOpen"
        @click="queryOpen = !queryOpen"
      >
        {{ queryOpen ? '▾' : '◂' }} 查询条件{{ label ? ' - ' + label : '' }}
      </button>
      <button
        v-if="queryOpen && rows.overflow.value"
        type="button"
        class="query-more"
        :aria-expanded="rows.open.value"
        :disabled="rows.hiddenFilled.value"
        :title="rows.hiddenFilled.value ? '隐藏的条件已有值，清空后才能收起' : undefined"
        @click="rows.toggle"
      >
        {{ rows.open.value ? '收起 ▴' : '更多条件 ▾' }}
      </button>
    </div>
    <form
      v-show="queryOpen"
      ref="formRef"
      class="query-fields"
      @submit.prevent="!loading && emit('search')"
    >
      <!-- div, not label: a label forwards clicks to its first control and closes selects. -->
      <div
        v-for="(f, index) in conditions"
        v-show="rows.shown(index)"
        :key="f.key"
        class="query-field"
      >
        <span>{{ f.label }}</span>
        <QueryCondition
          :model-value="filters[f.key]"
          :field="f"
          :record="filters"
          @update:model-value="filters = updateDependentValues(conditions, filters, f.key, $event)"
          @jump="(table, id) => emit('jump', table, id)"
        />
      </div>
      <button type="submit" class="visually-hidden" tabindex="-1" aria-hidden="true">查找</button>
    </form>
  </section>
</template>
<style scoped>
.visually-hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  border: 0;
  padding: 0;
}
</style>
