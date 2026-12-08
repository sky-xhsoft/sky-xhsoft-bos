<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'
type Binding = {
  id: number
  command_key: string
  directory_id: number
  label: string
  description: string
  order_no: number
  isactive: string
  version: string
}
const bindings = ref<Binding[]>()
const draft = ref<Binding>()
const busy = ref(false)
const error = ref('')
const path = '/b/command-bindings'
async function load() {
  busy.value = true
  error.value = ''
  try {
    bindings.value = (await api<{ bindings: Binding[] }>(path)).bindings
    draft.value = undefined
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function save() {
  busy.value = true
  error.value = ''
  try {
    await api(path, 'PUT', draft.value)
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="命令入口绑定">
    <button type="button" :disabled="busy" @click="load">入口绑定</button>
    <p v-if="error" role="alert">{{ error }}</p>
    <fieldset v-if="bindings" :disabled="busy">
      <legend>命令入口草稿</legend>
      <template v-if="!draft">
        <button v-for="b in bindings" :key="b.id" type="button" @click="draft = { ...b }">
          {{ b.command_key }} · {{ b.label }}{{ b.isactive === 'N' ? '（停用）' : '' }}
        </button>
      </template>
      <template v-else>
        <p>{{ draft.command_key }}</p>
        <label>
          附加授权目录 ID
          <input v-model.number="draft.directory_id" type="number" min="1" />
        </label>
        <label>
          名称
          <input v-model="draft.label" maxlength="120" />
        </label>
        <label>
          说明
          <textarea v-model="draft.description" maxlength="1000" />
        </label>
        <label>
          顺序
          <input v-model.number="draft.order_no" type="number" />
        </label>
        <label>
          <input v-model="draft.isactive" type="checkbox" true-value="Y" false-value="N" />
          启用
        </label>
        <button type="button" @click="save">保存草稿</button>
        <button type="button" @click="draft = undefined">取消</button>
      </template>
    </fieldset>
  </section>
</template>
