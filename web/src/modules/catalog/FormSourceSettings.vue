<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../api'

interface SourceDraft {
  source_key: string
  source_props: unknown
  version: string
}

const props = defineProps<{ id: number }>()
const draft = ref<SourceDraft>()
type SourceChoice = { value: string; label: string }
const registered = ref<SourceChoice | null>(null)
const contract = ref('')
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const path = () => '/forms/' + props.id + '/data-source'
async function load() {
  const result = await api<{ draft: SourceDraft; registered_source: SourceChoice | null }>(path())
  draft.value = result.draft
  registered.value = result.registered_source
  contract.value =
    result.draft.source_props == null ? '' : JSON.stringify(result.draft.source_props)
}
onMounted(async () => {
  try {
    await load()
  } catch (e) {
    error.value = (e as Error).message
  }
})
async function save() {
  if (!draft.value || busy.value) return
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    await api(path(), 'PUT', {
      ...draft.value,
      source_props: contract.value ? JSON.parse(contract.value) : null,
    })
    await load()
    saved.value = true
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section aria-label="数据来源">
    <h3>数据来源</h3>
    <p>
      受管来源的来源键和参数独立于物理表映射。此处保留受控来源编辑及服务端契约校验；逻辑表的映射目标在表单基础属性维护。
    </p>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-alert v-if="saved" type="success">草稿已保存，发布后生效</a-alert>
    <form v-if="draft && registered" @submit.prevent="save">
      <label>
        受管来源
        <select v-model="draft.source_key">
          <option :value="registered.value">{{ registered.label }}</option>
        </select>
      </label>
      <label>
        来源契约
        <textarea v-model="contract" maxlength="200" />
      </label>
      <a-button html-type="submit" :loading="busy">保存数据源</a-button>
    </form>
    <p v-else-if="draft">未注册受管来源。实际物理表名或逻辑表映射目标请查看表单基础属性。</p>
  </section>
</template>
