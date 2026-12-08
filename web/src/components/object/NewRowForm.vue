<script setup lang="ts">
import { editable, type Row } from '../../api'
import { useChildRowEditor, type ChildRowProps } from '../../composables/useChildRowEditor'
import { referenceParents } from '../../modules/catalog/references'
import FieldControl from '../common/FieldControl.vue'
const props = defineProps<ChildRowProps>()
const emit = defineEmits<{
  saved: []
  staged: [values: Record<string, unknown>]
  updated: [row: Row, values: Record<string, unknown>]
  error: [message: string]
  jump: [table: string, id: number]
}>()
const {
  opened,
  recordID,
  form,
  fields,
  fixedKey,
  isNew,
  canSave,
  clearAfter,
  quickSave,
  error,
  busy,
  hasDirty,
  activate,
  cancel,
  save,
} = useChildRowEditor(props, emit)
defineExpose({ activate, hasDirty, cancel, recordID, isBusy: () => busy.value })
function enter(event: KeyboardEvent) {
  if (
    event.target instanceof HTMLTextAreaElement ||
    event.target instanceof HTMLButtonElement ||
    event.ctrlKey ||
    event.altKey ||
    event.shiftKey
  )
    return
  event.preventDefault()
  void save()
}
</script>
<template>
  <section class="new-row-card" :aria-busy="busy">
    <a-button
      v-if="!readonly && model.mask?.includes('A')"
      :disabled="blocked || busy"
      @click="activate(null)"
    >
      新增行
    </a-button>
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <form v-if="opened" class="new-row-form" @submit.prevent="save" @keydown.enter="enter">
      <strong v-if="!isNew" class="row-editor-title">
        {{ canSave ? '编辑行' : '查看行' }} {{ recordID }}
      </strong>
      <template v-for="f in fields" :key="f.key">
        <div
          v-if="f.display_type === 'blank'"
          class="row-blank"
          :data-field-key="f.key"
          aria-hidden="true"
        />
        <div v-else-if="f.display_type === 'hr'" class="row-divider" :data-field-key="f.key">
          {{ f.label }}
        </div>
        <label
          v-else
          :data-field-key="f.key"
          :class="{ 'required-label': canSave && f.required && editable(f, isNew) }"
        >
          <span>{{ f.label }}{{ canSave && f.required && editable(f, isNew) ? ' *' : '' }}</span>
          <FieldControl
            v-model="form[f.key]"
            :field="f"
            :reference-record="form"
            :siblings="fields"
            :readonly="!canSave || !editable(f, isNew)"
            :disabled="busy || (!!parent && f.key === fixedKey)"
            @update:model-value="
              fields
                .filter((child) => referenceParents(child).includes(f.key))
                .forEach((child) => (form[child.key] = null))
            "
            @jump="(table, id) => emit('jump', table, id)"
          />
        </label>
      </template>
      <div class="new-row-actions">
        <a-checkbox v-if="canSave && isNew" v-model="clearAfter">新增后清空</a-checkbox>
        <a-checkbox v-if="canSave" v-model="quickSave">输入后立刻保存</a-checkbox>
        <a-button v-if="canSave" type="primary" html-type="submit" :loading="busy">保存行</a-button>
        <a-button :disabled="busy" @click="cancel">取消行</a-button>
      </div>
    </form>
  </section>
</template>
<style scoped>
.row-editor-title {
  grid-column: 1 / -1;
}
.row-blank,
.row-divider {
  grid-column: 1 / -1;
  min-height: var(--density-gap);
}
.row-divider {
  border-bottom: 1px solid var(--color-border-2);
  color: var(--color-text-3);
}
</style>
