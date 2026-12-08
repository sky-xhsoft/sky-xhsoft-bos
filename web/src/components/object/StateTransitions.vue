<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '../../api'

interface Choice {
  code: string
  target: string
  confirmation?: string
}
interface View {
  source: string
  version: string
  choices: Choice[]
}
const props = defineProps<{ table: string; id: number; dirty: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const view = ref<View>()
const busy = ref(false)
const error = ref('')
const url = () => `/data/${props.table}/${props.id}/transitions`
let generation = 0
watch(
  () => [props.table, props.id, props.dirty],
  () => {
    generation++
    view.value = undefined
    error.value = ''
    busy.value = false
  },
)
async function load() {
  const current = generation
  busy.value = true
  error.value = ''
  try {
    const result = await api<View>(url())
    if (current === generation) view.value = result
  } catch (e) {
    if (current === generation) error.value = (e as Error).message
  } finally {
    if (current === generation) busy.value = false
  }
}
async function execute(c: Choice) {
  if (!view.value || props.dirty || (c.confirmation && !window.confirm(c.confirmation))) return
  const current = generation
  busy.value = true
  try {
    await api(url(), 'POST', {
      source: view.value.source,
      version: view.value.version,
      code: c.code,
      target: c.target,
      confirmed: !!c.confirmation,
    })
    if (current === generation) emit('refresh')
  } catch (e) {
    if (current === generation) error.value = (e as Error).message
  } finally {
    if (current === generation) {
      busy.value = false
      view.value = undefined
    }
  }
}
</script>
<template>
  <button type="button" :disabled="dirty || busy" @click="load">状态流转</button>
  <template v-if="view">
    <button
      v-for="c in view.choices"
      :key="c.code"
      type="button"
      :disabled="dirty || busy"
      @click="execute(c)"
    >
      {{ c.code }} → {{ c.target }}
    </button>
    <span v-if="!view.choices.length">当前没有可执行的流转</span>
  </template>
  <span v-if="error" role="alert">{{ error }}</span>
</template>
