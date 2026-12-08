<script setup lang="ts">
import { computed } from 'vue'
import type { FieldGroup } from '../../api'
import ObjectForm from '../../components/object/ObjectForm.vue'
import { useExtensionContext } from '../../views/extensionContext'
import ReportFile from '../print/ReportFile.vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<{
  groups: FieldGroup[]
  columns: number
  readonly: boolean
  isNew: boolean
  dirty: boolean
}>()
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ save: []; dirty: []; jump: [table: string, id: number] }>()
const { editor } = useExtensionContext()
const id = computed(() => editor.current.value?.id ?? undefined)
const fileSlot = computed(() => 'field-' + (editor.model.value?.ui?.file_field ?? ''))
const writable = computed(() => !props.readonly && editor.model.value?.mask.includes('M'))
const printTemplate = computed(() => ['P', 'L'].includes(String(form.value.reporttype)))
const savedPrintTemplate = computed(() =>
  ['P', 'L'].includes(String(editor.original.value.reporttype)),
)
</script>
<template>
  <ObjectForm
    v-model="form"
    v-bind="props"
    :fold="editor.model.value?.fold"
    @save="emit('save')"
    @dirty="emit('dirty')"
    @jump="(table, row) => emit('jump', table, row)"
  >
    <template v-if="printTemplate && editor.model.value?.ui?.file_field" #[fileSlot]>
      <ReportFile
        v-if="id && savedPrintTemplate && editor.model.value"
        :id="id"
        :table="editor.model.value.name"
        :readonly="!writable"
        :dirty="dirty"
      />
      <span v-else>保存模板后上传 JRXML。</span>
    </template>
  </ObjectForm>
</template>
