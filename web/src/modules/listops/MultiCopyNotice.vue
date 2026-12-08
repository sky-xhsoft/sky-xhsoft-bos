<script setup lang="ts">
import { computed } from 'vue'
import { canCopyDetails, type CopyDraft } from './useMultiCopy'
const props = defineProps<{
  drafts: CopyDraft[]
  heading: string
  rules: string[]
  rowView: boolean
}>()
const emit = defineEmits<{ source: [] }>()
const eligible = computed(() => props.drafts.filter((d) => canCopyDetails(d.source)))
const checked = computed(() => eligible.value.filter((d) => d.details).length)
const details = computed(() => {
  const groups = new Map<string, { label: string; count: number; reasons: Set<string> }>()
  for (const draft of props.drafts) {
    for (const detail of draft.source.details ?? []) {
      const group = groups.get(detail.table) ?? {
        label: detail.label,
        count: 0,
        reasons: new Set<string>(),
      }
      if (detail.readable) group.count += detail.count
      const reason = !detail.readable
        ? '没有查看权限'
        : detail.copy_blocked || (!detail.creatable && detail.reason)
      if (reason) group.reasons.add(reason)
      groups.set(detail.table, group)
    }
  }
  return [...groups.values()]
})
function toggle() {
  const next = checked.value !== eligible.value.length
  for (const d of eligible.value) {
    d.details = next
    d.error = undefined
  }
}
</script>
<template>
  <section class="copy-notice">
    <div class="notice-title">
      <strong>{{ heading }}</strong>
      <a-link v-if="rowView" href="#" @click.prevent="emit('source')">打开来源记录</a-link>
      <span v-else>来源见各行链接</span>
    </div>
    <div v-if="rules.length">需逐行处理：{{ rules.join('；') }}</div>
    <div class="notice-details">
      <a-checkbox
        :model-value="checked > 0 && checked === eligible.length"
        :indeterminate="checked > 0 && checked < eligible.length"
        :disabled="!eligible.length"
        @change="toggle"
      >
        同时复制明细
      </a-checkbox>
      <span v-for="detail in details" :key="detail.label">
        {{ detail.label }}（{{ detail.count }} 条）{{ [...detail.reasons].join('、') }}
      </span>
      <span v-if="!details.length">无可复制明细</span>
      <span v-if="!rowView && eligible.length && eligible.length < drafts.length">
        可勾选 {{ eligible.length }} 行
      </span>
      <span>明细随新记录一并保存，默认不复制</span>
    </div>
  </section>
</template>
<style scoped>
.copy-notice {
  background: var(--color-primary-light-1);
  border: 1px solid var(--color-primary-light-3);
  padding: 9px 14px;
  color: var(--color-text-2);
  line-height: 1.7;
}
.notice-title,
.notice-details {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.notice-title {
  justify-content: space-between;
}
.notice-title strong {
  color: rgb(var(--primary-6));
}
.notice-details > span:last-child,
.notice-title > span {
  color: var(--color-text-3);
}
</style>
