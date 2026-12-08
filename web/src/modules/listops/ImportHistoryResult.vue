<script setup lang="ts">
import type { Outcome } from './types'

defineProps<{ id: string; outcome: Outcome }>()
defineEmits<{ close: [] }>()
</script>

<template>
  <section class="operation-outcome" aria-label="历史导入结果">
    <h3>历史导入结果（只读）</h3>
    <p>
      任务 {{ id }} ·
      {{
        outcome.state === 'queued' || outcome.state === 'running'
          ? '处理中'
          : outcome.rolled_back
            ? '整批已回滚'
            : '处理结果'
      }}
    </p>
    <p v-if="outcome.message">{{ outcome.message }}</p>
    <p>
      找到 {{ outcome.found }}，成功 {{ outcome.succeeded }}，失败 {{ outcome.failed }}，跳过
      {{ outcome.skipped }}
    </p>
    <p v-for="row in outcome.rows?.filter((row) => !row.success && row.error)" :key="row.index">
      第 {{ row.index }} 行：{{ row.error }}
    </p>
    <a-button @click="$emit('close')">关闭历史结果</a-button>
  </section>
</template>

<style scoped src="./morePanels.css"></style>
