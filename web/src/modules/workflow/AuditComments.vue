<script setup lang="ts">
import { dateLabel, type Detail } from './runtime'
defineProps<{ comments: Detail['comments']; busy: boolean }>()
const note = defineModel<string>('note', { required: true })
const emit = defineEmits<{ add: [] }>()
</script>
<template>
  <section class="d-readonly-card">
    <h3>批注</h3>
    <p v-if="!comments.length">暂无批注</p>
    <article v-for="c in comments" :key="c.id" class="d-comment">
      <p>{{ c.content }}</p>
      <small>
        {{ c.originalName }}
        <template v-if="c.actorName && c.actorName !== c.originalName">
          · 操作者 {{ c.actorName }}
        </template>
        · {{ dateLabel(c.creationdate) }}
      </small>
    </article>
    <label>
      加批注
      <a-textarea
        v-model="note"
        :textarea-attrs="{ 'aria-label': '新增批注' }"
        :max-length="255"
        show-word-limit
      />
    </label>
    <a-button :disabled="!note.trim()" :loading="busy" @click="emit('add')">添加批注</a-button>
  </section>
</template>
<style scoped src="./auditDialog.css"></style>
