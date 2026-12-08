<script setup lang="ts">
import ManagedNavigationPage from '../catalog/ManagedNavigationPage.vue'
import { DataPage } from '../../views/registry'
import { toNavigationTarget } from '../../router/urlProtocol'
import type { ContainerEntry } from '../../router/containerHost'

defineProps<{
  entry: ContainerEntry
  title: string
  setRef: (el: unknown) => void
}>()

const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <DataPage
    v-if="entry.target.kind === 'record'"
    :ref="setRef"
    :table="entry.target.table"
    :label="title"
    :record="{
      table: entry.target.table,
      id: Number.isFinite(Number(entry.target.id)) ? Number(entry.target.id) : null,
    }"
    :initial-tab="entry.target.tab"
    :embedded="true"
    @record-close="emit('close')"
  />
  <DataPage
    v-else-if="entry.target.kind === 'new'"
    :ref="setRef"
    :table="entry.target.table"
    :label="title"
    :record="{ table: entry.target.table, id: null }"
    :default-values="entry.target.defaults"
    :embedded="true"
    @record-close="emit('close')"
  />
  <DataPage
    v-else-if="entry.target.kind === 'table' && entry.target.filter"
    :ref="setRef"
    :table="entry.target.table"
    :label="title"
    :initial-filter="entry.target.filter"
    :initial-layout="entry.target.layoutId"
    :generic-list="!!entry.target.layout"
  />
  <ManagedNavigationPage v-else :target="toNavigationTarget(entry.target)!" :label="title" />
</template>
