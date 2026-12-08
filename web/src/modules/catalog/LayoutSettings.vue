<script setup lang="ts">
import { confirmDiscard } from '../../components/common/discard'
import { ref } from 'vue'
import { api, type Model, type Ref } from '../../api'
const props = defineProps<{ table: string }>()
const visible = ref(false)
const model = ref<Model>()
const lists = ref<Ref[]>([])
const binding = ref({ default_layout: 0, list_ui_id: 0, revision: 0 })
const error = ref('')
const saving = ref(false)
const baseline = ref('')
function close() {
  if (!saving.value)
    confirmDiscard(JSON.stringify(binding.value) !== baseline.value, () => {
      visible.value = false
    })
}
async function open() {
  error.value = ''
  try {
    ;[model.value, binding.value, lists.value] = await Promise.all([
      api<Model>(`/meta/${props.table}`),
      api<typeof binding.value>(`/b/layouts/${props.table}`),
      api<Ref[]>('/references/150002?limit=10000'),
    ])
    baseline.value = JSON.stringify(binding.value)
    visible.value = true
  } catch (e) {
    error.value = (e as Error).message
  }
}
async function save() {
  saving.value = true
  try {
    await api(`/b/layouts/${props.table}`, 'PUT', binding.value)
    visible.value = false
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <a-button @click="open">布局优先级设置</a-button>
  <a-modal
    :visible="visible"
    :mask-closable="false"
    title="布局优先级设置"
    width="var(--density-dialog-small)"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :footer="true"
    @cancel="close"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <p>
      当前选择 → 个人默认 → 系统默认 →
      首个可用系统视图。显示配置只提供版式，不改变字段权限和数据范围。
    </p>
    <a-form :model="binding" layout="vertical">
      <a-form-item label="系统默认视图">
        <a-select
          v-model="binding.default_layout"
          aria-label="系统默认视图"
          :options="[
            { value: 0, label: '首个可用系统视图' },
            ...(model?.layouts
              .filter((l) => l.id >= 0 || l.shared)
              .map((l) => ({ value: l.id, label: l.name })) ?? []),
          ]"
        />
      </a-form-item>
      <a-form-item label="列表显示配置">
        <a-select
          v-model="binding.list_ui_id"
          aria-label="列表显示配置"
          :options="[
            { value: 0, label: '框架默认' },
            ...lists.map((l) => ({ value: l.id, label: l.label })),
          ]"
        />
      </a-form-item>
      <p>对象版式使用本表的“对象显示配置”。个人视图不会覆盖对象版式。</p>
    </a-form>
    <template #footer>
      <a-button :disabled="saving" @click="close">取消</a-button>
      <a-button type="primary" :loading="saving" @click="save">发布布局设置</a-button>
    </template>
  </a-modal>
</template>
