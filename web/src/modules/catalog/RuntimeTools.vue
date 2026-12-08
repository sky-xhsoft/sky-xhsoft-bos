<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'
const props = defineProps<{ table: string; id: number }>()
const value = ref('')
const error = ref('')
async function preview() {
  try {
    value.value = (await api<{ value: string }>(`/b/sequences/${props.id}/preview`)).value
  } catch (e) {
    error.value = (e as Error).message
  }
}
</script>
<template>
  <div>
    <a-button @click="preview">预览下一序号</a-button>
    <span v-if="value">{{ value }}（预览不消耗号码）</span>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
  </div>
</template>
