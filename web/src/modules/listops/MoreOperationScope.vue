<script setup lang="ts">
defineProps<{ pageCount: number; selectedCount: number; total: number; disabledResult: boolean }>()
const scope = defineModel<'page' | 'selected' | 'result'>({ required: true })
</script>
<template>
  <a-radio-group v-model="scope" aria-label="操作范围">
    <a-radio value="page">当前页（{{ pageCount }}）</a-radio>
    <a-radio value="selected" :disabled="!selectedCount">选中行（{{ selectedCount }}）</a-radio>
    <a-radio value="result" :disabled="disabledResult">全部结果（{{ total }}）</a-radio>
  </a-radio-group>
</template>
<style scoped src="./morePanels.css"></style>
