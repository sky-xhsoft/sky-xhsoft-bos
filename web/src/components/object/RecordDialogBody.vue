<script setup lang="ts">
import type { FieldGroup, Model, ObjectView } from '../../api'
import { resolveExtension } from '../../views/extensions'
import ObjectForm from './ObjectForm.vue'
import ObjectLogs from './ObjectLogs.vue'
import { ref, watch } from 'vue'
const props = defineProps<{
  model?: Model
  current: ObjectView
  groups: FieldGroup[]
  logGroups: FieldGroup[]
  readonly: boolean
  fieldsReadonly: boolean
  loading: boolean
  saving: boolean
  section: string
  dirty: boolean
}>()
const logsVisited = ref(false)
watch(
  [() => props.current.table, () => props.current.id],
  () => (logsVisited.value = props.section === 'logs'),
  { immediate: true },
)
watch(
  () => props.section,
  (section) => {
    if (section === 'logs') logsVisited.value = true
  },
)
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ dirty: []; save: []; jump: [table: string, id: number] }>()
</script>
<template>
  <a-spin :loading="loading" class="record-content" style="width: 100%">
    <template v-if="model">
      <fieldset
        v-show="section === 'fields'"
        class="object-fields-area"
        :disabled="loading || saving"
        :inert="loading || saving"
      >
        <slot name="fields">
          <component
            :is="resolveExtension(model, 'object-fields') || ObjectForm"
            v-model="form"
            :table="current.table"
            :parent-table="current.parent?.table"
            :groups="groups"
            v-bind="resolveExtension(model, 'object-fields') ? {} : { fold: model.fold }"
            :readonly="fieldsReadonly"
            :columns="Number(model.display?.object.cols) || 4"
            :is-new="current.id === null"
            :dirty="dirty"
            @save="emit('save')"
            @dirty="emit('dirty')"
            @jump="(table: string, id: number) => emit('jump', table, id)"
          />
        </slot>
        <slot name="details" />
        <slot name="inlineChildren" />
      </fieldset>
      <slot name="children" />
      <slot name="logs">
        <ObjectLogs
          v-if="logsVisited"
          v-show="section === 'logs'"
          :id="current.id"
          v-model="form"
          :active="section === 'logs'"
          :table="current.table"
          :groups="logGroups"
          :readonly="readonly"
          :is-new="current.id === null"
          @dirty="emit('dirty')"
          @jump="(table, id) => emit('jump', table, id)"
        />
      </slot>
    </template>
  </a-spin>
</template>
