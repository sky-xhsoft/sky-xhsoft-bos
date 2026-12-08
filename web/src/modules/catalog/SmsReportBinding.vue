<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'

const props = defineProps<{ id: number }>()
type Choice = { id: number; name: string }
type Binding = {
  report_or_view_ref: number
  sys_process_id: number
  queue_id: number
  template_ref: number
  recipient_policy: 'requester' | 'admin_group' | 'template'
  isactive: string
  version: string
}
type Settings = {
  binding: Binding
  /** The server's starting values for a form without a binding. */
  defaults: Omit<Binding, 'version'>
  choices: Record<'sources' | 'processes' | 'queues' | 'templates', Choice[]>
}
const settings = ref<Settings>()
const busy = ref(false)
const error = ref('')
const notice = ref('')
const path = () => `/forms/${props.id}/sms-report-binding`

async function load() {
  const data = await api<Settings>(path())
  if (!data.binding.version) {
    const {
      report_or_view_ref,
      sys_process_id,
      queue_id,
      template_ref,
      recipient_policy,
      isactive,
    } = data.defaults
    data.binding = {
      report_or_view_ref,
      sys_process_id,
      queue_id,
      template_ref,
      recipient_policy,
      isactive,
      version: '',
    }
  }
  settings.value = data
}
async function edit(save: boolean) {
  busy.value = true
  error.value = notice.value = ''
  try {
    if (save && settings.value) {
      const b = settings.value.binding
      await api(path(), 'PUT', {
        ...b,
        template_ref: b.recipient_policy === 'template' ? b.template_ref : 0,
      })
    }
    await load()
    if (save) notice.value = '短信报表草稿已保存，发布后生效'
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="短信报表">
    <button v-if="!settings" type="button" :disabled="busy" @click="edit(false)">短信报表</button>
    <form v-else @submit.prevent="edit(true)">
      <fieldset :disabled="busy">
        <legend>短信报表</legend>
        <label>
          报表来源
          <select v-model="settings.binding.report_or_view_ref" required>
            <option v-for="o in settings.choices.sources" :key="o.id" :value="o.id">
              {{ o.name }}
            </option>
          </select>
        </label>
        <label>
          任务程序
          <select v-model="settings.binding.sys_process_id" required>
            <option v-for="o in settings.choices.processes" :key="o.id" :value="o.id">
              {{ o.name }}
            </option>
          </select>
        </label>
        <label>
          队列
          <select v-model="settings.binding.queue_id" required>
            <option v-for="o in settings.choices.queues" :key="o.id" :value="o.id">
              {{ o.name }}
            </option>
          </select>
        </label>
        <label>
          收件人
          <select v-model="settings.binding.recipient_policy">
            <option value="requester">请求人</option>
            <option value="admin_group">请求人或管理员指定组</option>
            <option value="template">按模板路径</option>
          </select>
        </label>
        <label v-if="settings.binding.recipient_policy === 'template'">
          规则模板
          <select v-model="settings.binding.template_ref" required>
            <option v-for="o in settings.choices.templates" :key="o.id" :value="o.id">
              {{ o.name }}
            </option>
          </select>
        </label>
        <label>
          <input
            v-model="settings.binding.isactive"
            type="checkbox"
            true-value="Y"
            false-value="N"
          />
          启用
        </label>
        <button type="submit">保存短信报表草稿</button>
      </fieldset>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
  </section>
</template>
