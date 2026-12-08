<script setup lang="ts">
import { ref } from 'vue'
import { Message } from '../../components/common/messages'
import { api } from '../../api'
const props = defineProps<{ table: string; id: number }>()
const loading = ref(false)
async function clear() {
  loading.value = true
  try {
    await api(`/a/configs/${props.table}/${props.id}/clear`, 'POST', {})
    Message.success('配置缓存已刷新')
    window.dispatchEvent(new Event('a-portal-refresh'))
  } catch (e) {
    Message.error((e as Error).message)
  } finally {
    loading.value = false
  }
}
</script>
<template><a-button :loading="loading" @click="clear">刷新缓存</a-button></template>
