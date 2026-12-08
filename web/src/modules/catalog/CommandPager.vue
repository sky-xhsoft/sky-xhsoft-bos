<script setup lang="ts">
import ActionToolbar from '../../components/common/ActionToolbar.vue'

defineProps<{ page: number; more: boolean; pages?: number; busy?: boolean }>()
const emit = defineEmits<{ page: [page: number] }>()
</script>

<template>
  <ActionToolbar v-if="page > 1 || more">
    <a-button size="small" :disabled="page <= 1 || busy" @click="emit('page', page - 1)">
      上一页
    </a-button>
    <span role="status">
      第 {{ page }} 页
      <span v-if="pages">/ 共 {{ pages }} 页</span>
    </span>
    <a-button size="small" :disabled="!more || busy" @click="emit('page', page + 1)">
      下一页
    </a-button>
  </ActionToolbar>
</template>
