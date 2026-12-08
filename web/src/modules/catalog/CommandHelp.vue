<script setup lang="ts">
import { computed, ref, onMounted } from 'vue'
import { api } from '../../api'

interface Topic {
  id: string
  title: string
  steps: string[]
}
interface Help {
  source: string
  topics: Topic[]
}
const emit = defineEmits<{ executed: [] }>()
const guide = ref<Help>()
const query = ref('')
const error = ref('')
const loading = ref(false)
const topics = computed(() => {
  const term = query.value.trim().toLowerCase()
  return (
    guide.value?.topics.filter((topic) =>
      [topic.title, ...topic.steps].some((text) => text.toLowerCase().includes(term)),
    ) ?? []
  )
})

async function load() {
  error.value = ''
  loading.value = true
  try {
    guide.value = await api<Help>('/b/commands/WIKI', 'POST', {})
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
    emit('executed')
  }
}
function openTopic(id: string) {
  document.getElementById(`xhsky-help-${id}`)?.focus()
}
onMounted(load)
</script>

<template>
  <section aria-label="本地帮助" class="command-section">
    <p v-if="loading" role="status">正在加载本地帮助…</p>
    <a-alert v-if="error" type="error" role="alert">{{ error }}</a-alert>
    <a-button v-if="error" @click="load">重试</a-button>
    <template v-if="guide">
      <a-input
        v-model="query"
        :input-attrs="{ 'aria-label': '搜索帮助' }"
        placeholder="搜索标题或正文"
        allow-clear
      />
      <nav v-if="topics.length" aria-label="帮助目录" class="command-help-nav">
        <a
          v-for="topic in topics"
          :key="topic.id"
          :href="`#xhsky-help-${topic.id}`"
          @click.prevent="openTopic(topic.id)"
        >
          {{ topic.title }}
        </a>
      </nav>
      <a-empty v-else description="没有匹配的帮助主题" />
      <article v-for="topic in topics" :id="`xhsky-help-${topic.id}`" :key="topic.id" tabindex="-1">
        <h3>{{ topic.title }}</h3>
        <ul class="command-entries">
          <li v-for="step in topic.steps" :key="step">{{ step }}</li>
        </ul>
      </article>
      <small class="command-muted">{{ guide.source }}</small>
    </template>
  </section>
</template>
