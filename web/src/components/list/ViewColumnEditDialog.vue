<script setup lang="ts">
import { ref, watch } from 'vue'
const props = defineProps<{ visible: boolean; column: { c: string; d: string } }>()
const emit = defineEmits<{ confirm: [column: { c: string; d: string }]; cancel: [] }>()
const edit = ref({ c: props.column.c, d: props.column.d })
watch(
  () => props.column,
  (column) => {
    edit.value = { c: column.c, d: column.d }
  },
)
</script>
<template>
  <a-modal
    role="dialog"
    aria-modal="true"
    :visible="visible"
    title="编辑字段"
    width="min(550px, calc(100vw - 24px))"
    ok-text="确定"
    cancel-text="取消"
    @ok="emit('confirm', { ...edit })"
    @cancel="emit('cancel')"
  >
    <label class="querydef-field">
      字段引用
      <span class="required">*</span>
      :
      <a-input v-model="edit.c" :max-length="255" :input-attrs="{ 'aria-label': '字段引用' }" />
    </label>
    <label class="querydef-field">
      描述
      <span class="required">*</span>
      :
      <a-input v-model="edit.d" :max-length="80" :input-attrs="{ 'aria-label': '描述' }" />
    </label>
  </a-modal>
</template>
<style scoped>
.querydef-field {
  display: grid;
  grid-template-columns: 110px minmax(0, 1fr);
  align-items: center;
  margin-bottom: 10px;
}
.required {
  color: rgb(var(--danger-6));
}
</style>
