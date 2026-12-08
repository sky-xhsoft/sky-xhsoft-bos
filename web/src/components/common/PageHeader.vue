<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'
import { Message } from './messages'
defineProps<{ title: string; table?: string; status?: string }>()
const error = ref('')
async function favorite(table: string) {
  try {
    await api('/favorites', 'POST', { table })
    window.dispatchEvent(new Event('xhsky-favorites-changed'))
    Message.success('已加入我的收藏夹')
  } catch (e) {
    error.value = (e as Error).message
  }
}
</script>
<template>
  <header class="page-header">
    <h1>{{ title }}</h1>
    <a-tag v-if="status" :color="status === '只读' ? 'gray' : 'orange'">{{ status }}</a-tag>
    <div class="page-header-actions">
      <slot />
      <a-button v-if="table" type="text" aria-label="收藏当前页面" @click="favorite(table)">
        ☆ 收藏
      </a-button>
    </div>
  </header>
  <a-alert v-if="error" type="error" closable @close="error = ''">{{ error }}</a-alert>
</template>
