<script setup lang="ts">
import { editable, type FieldGroup } from '../../api'
import { computed, defineAsyncComponent, inject, ref, watch } from 'vue'
import { fieldActionContext } from './fieldActionContext'
import { fieldErrorsKey } from './validation'
import { updateDependentValues } from '../../modules/catalog/references'
import FieldControl from '../common/FieldControl.vue'
import { clearHiddenValues, fieldVisible } from '../common/fieldDisplay'
const ActionBar = defineAsyncComponent(() => import('../../modules/catalog/ActionBar.vue'))
const actionContext = inject(fieldActionContext, undefined)
const props = defineProps<{
  readonly?: boolean
  groups: FieldGroup[]
  isNew: boolean
  /** PROPS isFold: hr sections fold on click (oc.fold); as in the original, all start expanded. */
  fold?: boolean
}>()
const errors = inject(fieldErrorsKey, ref<Record<string, string>>({}))
const initial = (groups: FieldGroup[]) => groups.map((g) => g.key)
const expanded = ref(initial(props.groups))
const allFields = computed(() => props.groups.flatMap((g) => g.fields))
watch(
  () => props.groups,
  (groups) => {
    expanded.value = initial(groups)
  },
)
watch(errors, (values) => {
  for (const group of props.groups)
    if (group.fields.some((f) => values[f.key]) && !expanded.value.includes(group.key))
      expanded.value.push(group.key)
})
const firstButtons = computed(() => {
  const first = new Map<number, string>()
  for (const f of allFields.value)
    if (f.action_id && !first.has(f.action_id)) first.set(f.action_id, f.key)
  return first
})
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ dirty: []; jump: [table: string, id: number] }>()
function update(key: string, value: unknown) {
  // SYS_COLUMN.VISIBLE_WHEN / CLEAR_WHEN_HIDDEN: the server clears the same fields on save.
  form.value = clearHiddenValues(
    allFields.value,
    updateDependentValues(allFields.value, form.value, key, value),
  )
  delete errors.value[key]
  emit('dirty')
}
</script>
<template>
  <a-collapse v-model:active-key="expanded" class="object-groups">
    <a-collapse-item v-for="group in groups" :key="group.key" :header="group.title">
      <div class="group-fields">
        <template
          v-for="field in group.fields.filter((f) => fieldVisible(f, form))"
          :key="field.key"
        >
          <!-- DisplaySetting blank: empty cells (columns x rows) keeping the layout. -->
          <div
            v-if="field.display_type === 'blank'"
            class="object-field object-blank"
            aria-hidden="true"
            :data-field-key="field.key"
            :style="{ '--field-columns': Math.max(1, field.display_cols ?? 1) }"
          />
          <div
            v-else-if="field.display_type === 'button'"
            class="object-field"
            :data-field-key="field.key"
            :style="{ '--field-columns': Math.max(1, field.display_cols ?? 1) }"
          >
            <ActionBar
              v-if="
                field.action_id &&
                firstButtons.get(field.action_id) === field.key &&
                field.source_table &&
                !isNew &&
                Number(form.id) > 0 &&
                actionContext
              "
              :table="field.source_table"
              :record="Number(form.id)"
              :ids="[Number(form.id)]"
              :draft="form"
              :placements="[]"
              :bound-action="field.action_id"
              :bound-label="field.label"
              :readonly="readonly"
              :dirty="actionContext.dirty()"
              :save="actionContext.save"
              @open="(table, id) => emit('jump', table, id)"
              @refresh="actionContext.refresh"
              @related="actionContext.related?.($event)"
              @close="actionContext.close?.()"
            />
            <slot v-else-if="!field.action_id" name="action" :field="field" />
          </div>
          <!-- A rich-text editor has its own buttons and a hidden image-upload input: inside a
               <label> any click would activate that input (file chooser), so it gets a <div>. -->
          <component
            :is="
              field.display_type === 'richtext' || $slots[`field-${field.key}`] ? 'div' : 'label'
            "
            v-else
            :key="field.key"
            :data-field-key="field.key"
            :style="{ '--field-columns': Math.max(1, field.display_cols ?? 1) }"
            :class="[
              'object-field',
              {
                'required-label': !readonly && field.required && editable(field, isNew),
                'field-invalid': errors[field.key],
              },
            ]"
          >
            <span>
              {{ field.label }}
              <b v-if="!readonly && field.required && editable(field, isNew)">*</b>
              <small v-if="!$slots[`field-${field.key}`] && (readonly || !editable(field, isNew))">
                只读
              </small>
            </span>
            <div class="field-value">
              <slot :name="`field-${field.key}`" :field="field">
                <slot name="field" :field="field" :update="update">
                  <FieldControl
                    :field="field"
                    :reference-record="form"
                    :siblings="allFields"
                    :model-value="form[field.key]"
                    :validation-error="errors[field.key]"
                    :reference-parent-value="
                      field.reference_parent ? form[field.reference_parent] : undefined
                    "
                    :readonly="readonly || !editable(field, isNew)"
                    @update:model-value="update(field.key, $event)"
                    @jump="(table, id) => emit('jump', table, id)"
                  />
                </slot>
              </slot>
              <small v-if="field.show_comments && field.comments" class="field-comment">
                {{ field.comments }}
              </small>
              <small v-if="errors[field.key]" class="field-error" role="alert">
                {{ errors[field.key] }}
              </small>
            </div>
          </component>
        </template>
      </div>
    </a-collapse-item>
  </a-collapse>
</template>
<style scoped>
.object-groups .group-fields {
  --field-grid-cols: var(--portal-columns, var(--b-object-cols, 4));
  grid-template-columns: repeat(var(--field-grid-cols), minmax(0, 1fr));
}
.object-field {
  grid-column: span min(var(--field-columns), var(--field-grid-cols));
}
/* Object cells own their width; shared query/inline controls keep metadata sizing. */
.field-value
  > :deep(
    .control-wrap
      > :is(
        .arco-input-wrapper,
        .arco-input-number,
        .arco-picker,
        .arco-textarea-wrapper,
        .adaptive-select,
        .reference-control,
        .field-readonly,
        .json-control
      )
  ) {
  width: 100% !important;
  min-width: 0;
  max-width: 100%;
}
.field-value > :deep(.control-wrap > .reference-control > .reference-input) {
  flex: 1 1 0;
}
.object-field .field-comment {
  color: var(--color-text-3);
  font-size: var(--density-font);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (max-width: 1100px) {
  .object-groups .group-fields {
    --field-grid-cols: min(2, var(--portal-columns, var(--b-object-cols, 4)));
  }
}
@media (max-width: 700px) {
  .object-groups .group-fields {
    --field-grid-cols: 1;
  }
}
</style>
