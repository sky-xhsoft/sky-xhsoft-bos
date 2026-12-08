<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '../../api'
import { addDimension, type Dimension } from './definition'
const props = defineProps<{ table: string; disabled?: boolean }>()
const emit = defineEmits<{ add: [Dimension] }>()
const path = ref('')
const nodes = ref<{ c: string; d: string; ref?: boolean }[]>([])
const selected = ref('')
const error = ref('')
let ticket = 0
async function load() {
  const current = ++ticket
  error.value = ''
  try {
    const result = await api<typeof nodes.value>(
      `/views/${props.table}/columns?path=${encodeURIComponent(path.value)}`,
    )
    if (current === ticket) {
      nodes.value = result
      selected.value = result[0]?.c ?? ''
    }
  } catch (e) {
    if (current === ticket) error.value = (e as Error).message
  }
}
watch([() => props.table, path], load, { immediate: true })
function expand() {
  path.value = selected.value.split('.')[1] ?? ''
}
function add() {
  const node = nodes.value.find((n) => n.c === selected.value)
  if (node)
    emit('add', {
      ...addDimension({ id: 0, key: '', label: node.d, type: 'text' }, props.table),
      columnlink: node.c,
    })
}
</script>
<template>
  <details>
    <summary>引用字段维度</summary>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <p>{{ path || '事实表' }}（最多8级；每一级都检查字段与行权限）</p>
    <a-select
      v-model="selected"
      :options="nodes.map((n) => ({ value: n.c, label: n.d }))"
      :disabled="disabled"
      aria-label="引用字段"
    />
    <a-space wrap>
      <a-button :disabled="disabled || !nodes.find((n) => n.c === selected)?.ref" @click="expand">
        展开引用字段
      </a-button>
      <a-button
        :disabled="disabled || !path"
        @click="path = path.split(';').slice(0, -1).join(';')"
      >
        返回上一级
      </a-button>
      <a-button :disabled="disabled || !selected" @click="add">添加引用维度</a-button>
    </a-space>
  </details>
</template>
