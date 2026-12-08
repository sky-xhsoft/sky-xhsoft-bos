<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'

const props = defineProps<{ id: number }>()
type Choice = { value: number; label: string }
type Settings = { configured: boolean; fields: number[]; version: string; choices: Choice[] }
const settings = ref<Settings>()
const error = ref('')
const status = ref('')
const busy = ref(false)
const selected = ref<number>()
const path = () => `/forms/${props.id}/reference-labels`

async function load() {
  error.value = ''
  busy.value = true
  try {
    settings.value = await api<Settings>(path())
    selected.value = undefined
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function add() {
  if (!settings.value || !selected.value || settings.value.fields.includes(selected.value)) return
  settings.value.fields.push(selected.value)
  selected.value = undefined
}

function move(index: number, delta: number) {
  const fields = settings.value?.fields
  if (!fields || index + delta < 0 || index + delta >= fields.length) return
  const [field] = fields.splice(index, 1)
  fields.splice(index + delta, 0, field)
}

async function save() {
  if (!settings.value) return
  const { configured, fields, version } = settings.value
  status.value = ''
  error.value = ''
  busy.value = true
  try {
    await api(path(), 'PUT', { configured, fields: configured ? fields : [], version })
    await load()
    status.value = '草稿已保存，发布后生效'
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section aria-label="引用标签">
    <button v-if="!settings" type="button" :disabled="busy" @click="load">引用标签</button>
    <fieldset v-else :disabled="busy">
      <legend>引用标签</legend>
      <label>
        <input v-model="settings.configured" type="checkbox" />
        显式配置标签字段及顺序
      </label>
      <template v-if="settings.configured">
        <ol>
          <li v-for="(field, index) in settings.fields" :key="field">
            {{ settings.choices.find((choice) => choice.value === field)?.label ?? field }}
            <button type="button" :disabled="index === 0" @click="move(index, -1)">上移</button>
            <button
              type="button"
              :disabled="index === settings.fields.length - 1"
              @click="move(index, 1)"
            >
              下移
            </button>
            <button type="button" @click="settings.fields.splice(index, 1)">移除</button>
          </li>
        </ol>
        <label>
          标签字段
          <select v-model="selected">
            <option :value="undefined" disabled>请选择</option>
            <option
              v-for="choice in settings.choices"
              :key="choice.value"
              :value="choice.value"
              :disabled="settings.fields.includes(choice.value)"
            >
              {{ choice.label }}
            </option>
          </select>
        </label>
        <button type="button" :disabled="!selected" @click="add">添加</button>
        <p>
          字段按上述顺序组合。示例：选择「编码」「名称」时，标签依次包含编码与名称；实际显示仍受字段读取权限限制。
        </p>
        <p>显式字段留空时继续使用现有的可读 DK 或 ID 回退。</p>
      </template>
      <p>取消显式配置后恢复系统原有回退策略。AK 用于引用搜索，DK 及历史标签的现有语义保持不变。</p>
      <button type="button" class="config-primary" @click="save">保存草稿</button>
      <button type="button" @click="load">刷新</button>
    </fieldset>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="status" role="status">{{ status }}</p>
  </section>
</template>
