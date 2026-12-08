<script setup lang="ts">
import DialogMaxButton from '../../components/common/DialogMaxButton.vue'
import { useDialogMaximize } from '../../composables/useDialogMaximize'
import { useCloseScope } from '../../components/common/closeScope'
import { computed, watch } from 'vue'
import { useObjectEditor } from '../../composables/useObjectEditor'
import ObjectToolbar from '../../components/object/ObjectToolbar.vue'
import ObjectForm from '../../components/object/ObjectForm.vue'
import ObjectLogs from '../../components/object/ObjectLogs.vue'
const { maximized: dialogMaximized } = useDialogMaximize()
const props = defineProps<{ table: string; id: number; config: Record<string, unknown> }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const editor = useObjectEditor()
const { current, model, form, error, loading, saving, dirty, groups, logGroups, requestOpen } =
  editor
const { requestClose } = useCloseScope(
  () => dirty.value,
  () => saving.value,
)
function close() {
  requestClose(() => emit('close'))
}
watch(current, (value, previous) => {
  if (previous && !value) {
    emit('saved')
    emit('close')
  }
})
const config = computed(() => ({ ...model.value?.display?.object, ...props.config }))
const viewOnly = computed(
  () => config.value.defaultaction === 'VIEW' || !model.value?.mask.includes('M'),
)
watch(
  [model, viewOnly],
  () => {
    editor.viewOnly.value = viewOnly.value
  },
  { immediate: true },
)
const presentation = computed(() =>
  model.value ? { ...model.value, mask: viewOnly.value ? 'Q' : model.value.mask } : undefined,
)
const displayGroups = computed(() =>
  viewOnly.value
    ? groups.value.map((group) => ({
        ...group,
        fields: group.fields.map((field) => ({
          ...field,
          modifiable: false,
          mask: field.mask.slice(0, 3) + '0' + field.mask.slice(4),
        })),
      }))
    : groups.value,
)
const columns = computed(() => Number(config.value.cols) || 4)
watch(
  () => [props.table, props.id],
  () => requestOpen(props.table, props.id),
  { immediate: true },
)
const displayLogs = computed(() =>
  viewOnly.value
    ? logGroups.value.map((group) => ({
        ...group,
        fields: group.fields.map((field) => ({
          ...field,
          modifiable: false,
          mask: field.mask.slice(0, 3) + '0' + field.mask.slice(4),
        })),
      }))
    : logGroups.value,
)
async function save() {
  if (viewOnly.value) return
  await editor.save(async () => {
    // Notify the list at commit time, even if this window closes during its reload.
    emit('saved')
    return true
  })
}
</script>
<template>
  <a-modal
    :visible="true"
    :title="model?.label ?? '对象'"
    width="var(--density-dialog-record-width)"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    :modal-class="['a-portal-object', 'record-modal', { 'record-modal-max': dialogMaximized }]"
    @cancel="close"
  >
    <template #title>
      <div class="object-title">
        <h1>{{ model?.label ?? '对象' }}</h1>
        <DialogMaxButton />
      </div>
    </template>
    <ObjectToolbar
      v-if="current"
      :model="presentation"
      :current="current"
      :saving="saving"
      :loading="loading"
      @save="save"
      @refresh="editor.refresh"
      @close="close"
      @remove="editor.remove"
    />
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <div
      class="portal-object-fields record-content"
      :inert="loading || saving"
      :style="{ '--portal-columns': columns }"
      :data-columns="columns"
      :data-default-action="config.defaultaction"
    >
      <ObjectForm
        v-model="form"
        :groups="displayGroups"
        :readonly="viewOnly || loading || saving"
        :columns="columns"
        :is-new="false"
        :dirty="dirty"
        @dirty="dirty = true"
        @save="save"
      />
      <ObjectLogs
        v-model="form"
        :groups="displayLogs"
        :readonly="viewOnly || loading || saving"
        :is-new="false"
        @dirty="dirty = true"
      />
    </div>
    <template #footer>
      <div class="dialog-actions">
        <span v-if="dirty" class="dialog-secondary dirty-state">有未保存的修改</span>
      </div>
    </template>
  </a-modal>
</template>
<style scoped>
.portal-object-fields :deep(.group-fields) {
  grid-template-columns: repeat(var(--portal-columns), minmax(0, 1fr));
}
@media (max-width: 640px) {
  .portal-object-fields :deep(.group-fields) {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
