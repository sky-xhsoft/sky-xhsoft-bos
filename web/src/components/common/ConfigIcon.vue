<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { safeImageURL } from './imageURL'
const props = defineProps<{ src?: string; fallback?: string }>()
const failed = ref(false)
const source = computed(() => safeImageURL(props.src))
watch(source, () => (failed.value = false))
</script>
<template>
  <img v-if="source && !failed" class="config-icon" :src="source" alt="" @error="failed = true" />
  <span v-else-if="fallback" aria-hidden="true">{{ fallback }}</span>
</template>
<style scoped>
.config-icon {
  width: 1em;
  height: 1em;
  object-fit: contain;
  vertical-align: -0.125em;
  flex-shrink: 0;
}
</style>
