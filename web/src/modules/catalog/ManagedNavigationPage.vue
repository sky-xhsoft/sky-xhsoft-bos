<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import type { NavigationTarget } from '../../api'
import { DataPage, resolvePageComponent } from '../../views/registry'
import { ReportPage, legacyReportID } from '../report/views'

const PortalPage = defineAsyncComponent(() => import('../listops/PortalPage.vue'))
const props = defineProps<{ target: NavigationTarget; label: string; menuKey?: string }>()
const reportID = computed(() => props.target.report_id ?? legacyReportID(props.target.table))
const component = computed(() => resolvePageComponent(props.target.page_key))
</script>

<template>
  <template v-if="target.kind === 'page'">
    <DataPage
      v-if="target.page_key === 'page:managed' && typeof target.props?.table === 'string'"
      :table="target.props.table"
      :label="label"
    />
    <component :is="component" v-else-if="component" v-bind="target.props" />
    <a-alert v-else type="warning" role="alert">未知的定制页面标识 {{ target.page_key }}</a-alert>
  </template>
  <ReportPage
    v-else-if="reportID"
    :report-id="reportID"
    :label="label"
    :menu-key="menuKey"
    :bound-template="target.kind === 'report' ? !!target.bound_template : true"
  />
  <PortalPage v-else-if="target.portal" :portal-id="target.portal" />
  <DataPage
    v-else
    :table="target.table"
    :label="label"
    :initial-layout="target.layout"
    :generic-list="!!target.layout"
  />
</template>
