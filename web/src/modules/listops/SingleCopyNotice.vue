<script setup lang="ts">
import type { CopyDetail } from './types'
defineProps<{ source: string; count: number; details: CopyDetail[] }>()
const includeDetails = defineModel<boolean>({ required: true })
const emit = defineEmits<{ source: [] }>()
</script>
<template>
  <div class="copy-notice">
    <div class="copy-heading">
      <span>已从 {{ source }} 带入 {{ count }} 个字段，保存后才会新增记录</span>
      <a-link @click="emit('source')">打开来源记录</a-link>
    </div>
    <div>
      未带入：唯一字段（须填写）；序号（按规则重新生成）；状态、审核状态（重置为默认）；单据编号（保存时自动生成）
    </div>
    <div class="copy-details">
      <a-checkbox
        v-model="includeDetails"
        :disabled="
          !details.length ||
          details.some((d) => d.copy_blocked || (d.readable && d.count > 0 && !d.creatable))
        "
      >
        同时复制明细
      </a-checkbox>
      <span v-if="!details.length">无可复制明细</span>
      <span v-for="detail in details" :key="detail.table">
        {{ detail.label }}（{{ detail.count }} 条）
        <template v-if="!detail.readable">：没有查看权限，不复制</template>
        <template v-else-if="detail.copy_blocked">：{{ detail.copy_blocked }}</template>
        <template v-else-if="!detail.creatable">：{{ detail.reason || '没有新增权限' }}</template>
      </span>
      <span>明细作为新记录一并保存；默认不复制</span>
    </div>
  </div>
</template>
<style scoped>
.copy-notice {
  margin: 8px 12px;
  padding: 10px 14px;
  background: #e8f3ff;
  border: 1px solid #bedaff;
  color: #4e5969;
  font-size: 12px;
}
.copy-heading {
  display: flex;
  justify-content: space-between;
  color: #165dff;
  font-weight: 500;
}
.copy-details {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 4px;
}
</style>
