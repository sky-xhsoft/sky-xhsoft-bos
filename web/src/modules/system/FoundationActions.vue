<script setup lang="ts">
import ObjectActions from './ObjectActions.vue'
import { useExtensionContext } from '../../views/extensionContext'
const {
  editor: { current, model, form, refresh, requestOpen },
} = useExtensionContext()
</script>
<template>
  <ObjectActions
    v-if="current"
    :id="current.id"
    :table="current.table"
    :record="form"
    :mask="model?.mask || ''"
    @refresh="refresh"
    @open="(table, id) => requestOpen(table, id, undefined, true)"
  />
</template>
