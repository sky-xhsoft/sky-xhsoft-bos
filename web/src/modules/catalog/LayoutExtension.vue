<script setup lang="ts">
defineOptions({ inheritAttrs: false })
import LayoutSettings from './LayoutSettings.vue'
import { useExtensionContext } from '../../views/extensionContext'
const {
  editor: { model, form },
} = useExtensionContext()
</script>
<template>
  <LayoutSettings v-if="model?.mask.includes('M')" :table="String(form.name ?? '').toLowerCase()" />
</template>
