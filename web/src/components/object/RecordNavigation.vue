<script setup lang="ts">
defineProps<{
  dirty: boolean
  loading: boolean
  saving: boolean
  canPrevious: boolean
  canNext: boolean
}>()
const emit = defineEmits<{ move: [delta: -1 | 1] }>()
</script>
<template>
  <div class="object-navigation">
    <span v-if="dirty" class="dirty-state">有未保存的修改</span>
    <a-button type="text" :disabled="loading || saving || !canPrevious" @click="emit('move', -1)">
      ← 上一条
    </a-button>
    <a-button type="text" :disabled="loading || saving || !canNext" @click="emit('move', 1)">
      下一条 →
    </a-button>
  </div>
</template>
