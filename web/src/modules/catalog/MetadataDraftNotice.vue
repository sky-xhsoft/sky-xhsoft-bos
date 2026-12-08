<script setup lang="ts">
import { defineAsyncComponent, onMounted, onUnmounted, ref } from 'vue'
import { api } from '../../api'
import type { MetadataRecord } from './systemCommandTypes'
import type { PublicationStatus } from './MetaPublication.vue'
const SystemCommandDialog = defineAsyncComponent(() => import('./SystemCommandDialog.vue'))
const emit = defineEmits<{ jump: [record: MetadataRecord] }>()
function jump(record: MetadataRecord) {
  open.value = false
  emit('jump', record)
}
const count = ref(0)
const allowed = ref(false)
const open = ref(false)
let generation = 0
async function refresh() {
  const current = ++generation
  try {
    const caps = await api<Record<string, boolean>>('/b/capabilities')
    if (!caps['metadata.publish']) {
      if (current === generation) allowed.value = false
      return
    }
    const status = await api<PublicationStatus>('/b/commands/RELOAD_SCHEMA?summary=1')
    if (current !== generation) return
    allowed.value = true
    count.value = status.count
  } catch {
    if (current === generation) allowed.value = false
  }
}
const events = ['xhsky-meta-draft-saved', 'xhsky-meta-published', 'xhsky-policy-changed']
onMounted(() => {
  void refresh()
  events.forEach((event) => window.addEventListener(event, refresh))
})
onUnmounted(() => {
  generation++
  events.forEach((event) => window.removeEventListener(event, refresh))
})
</script>
<template>
  <a-button v-if="allowed && count" class="draft-notice" size="small" @click="open = true">
    有 {{ count }} 处未发布的结构修改 · 重新装载
  </a-button>
  <SystemCommandDialog
    v-if="open"
    :command="{
      id: 0,
      name: 'RELOAD_SCHEMA',
      label: '重新装载系统结构',
      status: 'available',
      reason: '',
    }"
    @close="open = false"
    @jump="jump"
  />
</template>
<style scoped>
.draft-notice {
  flex-shrink: 0;
  max-width: 100%;
  white-space: normal;
  height: auto;
  min-height: 28px;
}
</style>
