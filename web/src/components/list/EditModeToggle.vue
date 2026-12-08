<script setup lang="ts">
defineProps<{ editing: boolean }>()
const emit = defineEmits<{ toggle: [] }>()
const modeHint = '阅读模式：点击「打开」查看对象 / 编辑模式：直接编辑，保存后生效'
</script>
<template>
  <a-tooltip :content="modeHint">
    <span class="edit-mode-toggle" :title="modeHint">
      <a-switch
        :model-value="editing"
        size="small"
        aria-label="编辑模式"
        @change="emit('toggle')"
      />
      <span>编辑模式</span>
    </span>
  </a-tooltip>
</template>
