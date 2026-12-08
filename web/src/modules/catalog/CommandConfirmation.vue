<script setup lang="ts">
import ActionToolbar from '../../components/common/ActionToolbar.vue'

defineProps<{ message: string; action: string; busy: boolean; danger?: boolean }>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()
</script>

<template>
  <div class="command-confirm" role="group" aria-label="二次确认">
    <p>{{ message }}</p>
    <ActionToolbar>
      <a-button
        type="primary"
        :status="danger ? 'danger' : 'normal'"
        :loading="busy"
        @click="emit('confirm')"
      >
        {{ action }}
      </a-button>
      <a-button :disabled="busy" @click="emit('cancel')">取消</a-button>
    </ActionToolbar>
  </div>
</template>
