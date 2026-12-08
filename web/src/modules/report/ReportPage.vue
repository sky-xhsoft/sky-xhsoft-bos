<script setup lang="ts">
import { computed } from 'vue'
import { legacyReportID } from './views'
import PageHeader from '../../components/common/PageHeader.vue'
import ReportQueryPanel from './ReportQueryPanel.vue'
const props = defineProps<{
  table?: string
  reportId?: number
  menuKey?: string
  label: string
  boundTemplate?: boolean
}>()
const id = computed(() => props.reportId ?? legacyReportID(props.table ?? ''))
</script>
<template>
  <section class="ba-report-page">
    <PageHeader :title="label" />
    <ReportQueryPanel
      v-if="id"
      :id="id"
      :key="id"
      :menu-key="menuKey ?? table"
      :bound-template="boundTemplate"
    />
  </section>
</template>
<style scoped>
.ba-report-page {
  padding: 16px;
  min-width: 0;
  display: grid;
  gap: 16px;
}
</style>
