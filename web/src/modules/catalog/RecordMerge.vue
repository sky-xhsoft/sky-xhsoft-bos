<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../../api'

const props = defineProps<{ table: string; ids: number[] }>()
const emit = defineEmits<{ refresh: []; close: [] }>()
type Preview = {
  target: number
  source: number
  version: string
  fields: Record<
    string,
    { source: string | null; target: string | null; policy: string; choice: string }
  >
  links: { table: string; field: string; id: number }[]
}
const policies: Record<string, string> = {
  source: '使用来源',
  target: '保留目标',
  fill: '填补空值',
  reject: '拒绝冲突',
}
const selected = computed(() => JSON.stringify([props.table, ...props.ids]))
const preview = ref<Preview>(),
  choices = ref<Record<string, string>>({}),
  target = ref(props.ids[0])
const busy = ref(false),
  error = ref('')
watch(selected, () => emit('close'))
function changeTarget() {
  choices.value = {}
  preview.value = undefined
}
async function submit(execute: boolean) {
  const key = selected.value
  busy.value = true
  error.value = ''
  try {
    const result = await api<Preview>(
      `/duplicates/${props.table}/${execute ? 'execute' : 'preview'}`,
      'POST',
      {
        source: props.ids.find((id) => id !== target.value),
        target: target.value,
        choices: choices.value,
        version: execute ? preview.value?.version : '',
      },
    )
    if (key !== selected.value) return
    if (execute) {
      emit('refresh')
      emit('close')
      return
    }
    preview.value = result
    target.value = result.target
    choices.value = Object.fromEntries(
      Object.entries(result.fields)
        .filter(([, f]) => f.policy === 'choose')
        .map(([k, f]) => [k, f.choice]),
    )
  } catch (e) {
    preview.value = undefined
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <a-modal
    visible
    title="合并记录"
    :footer="false"
    :mask-closable="!busy"
    @cancel="!busy && emit('close')"
  >
    <fieldset :disabled="busy">
      <label>
        保留对象
        <select v-model.number="target" @change="changeTarget">
          <option v-for="id in ids" :key="id" :value="id">{{ id }}</option>
        </select>
      </label>
      <template v-if="preview">
        <p>
          归档 #{{ preview.source }}，保留 #{{ preview.target }}。待迁移关系
          {{ preview.links.length }} 条。
        </p>
        <table>
          <thead>
            <tr>
              <th>字段</th>
              <th>来源值</th>
              <th>目标值</th>
              <th>取舍</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(f, k) in preview.fields" :key="k">
              <td>{{ k }}</td>
              <td>{{ f.source }}</td>
              <td>{{ f.target }}</td>
              <td>
                <select
                  v-if="f.policy === 'choose'"
                  v-model="choices[k]"
                  :aria-label="String(k)"
                  @change="preview = undefined"
                >
                  <option value="source">使用来源</option>
                  <option value="target">保留目标</option>
                </select>
                <span v-else>{{ policies[f.policy] }}</span>
              </td>
            </tr>
          </tbody>
        </table>
        <ul>
          <li v-for="l in preview.links" :key="l.table + l.field + l.id">
            {{ l.table }} #{{ l.id }} · {{ l.field }}
          </li>
        </ul>
      </template>
      <button type="button" @click="submit(false)">生成预览</button>
      <button v-if="preview" type="button" @click="submit(true)">确认合并并归档来源</button>
      <p v-if="error" role="alert">{{ error }}</p>
    </fieldset>
  </a-modal>
</template>
