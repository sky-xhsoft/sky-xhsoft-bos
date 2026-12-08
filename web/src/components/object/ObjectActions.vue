<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Model, ObjectView } from '../../api'
import MoreActions from '../../modules/listops/MoreActions.vue'
import type { MoreExtraAction } from '../../api'
import { loadedListContext, listContext } from '../../modules/listops/context'
const props = defineProps<{
  model: Model
  current: ObjectView
  dirty: boolean
  save: () => Promise<boolean | void>
  discard: () => Promise<void>
  extraActions?: MoreExtraAction[]
}>()
const emit = defineEmits<{ saved: []; match: []; action: [id: number] }>()
const actions = ref<InstanceType<typeof MoreActions>>()
const context = computed(() =>
  props.current.id
    ? listContext(
        loadedListContext(
          props.current.table,
          {},
          '',
          'asc',
          props.model.default_layout,
          1,
          1,
          [{ id: props.current.id }],
          props.current.parent,
        ),
        [{ id: props.current.id }],
        props.dirty ? 1 : 0,
      )
    : undefined,
)
defineExpose({ copy: () => actions.value?.copy() })
</script>
<template>
  <MoreActions
    ref="actions"
    :model="model"
    :context="context"
    :total="1"
    :save="save"
    :discard="discard"
    :extra-actions="extraActions"
    object
    @saved="emit('saved')"
    @match="emit('match')"
    @action="emit('action', $event)"
  />
</template>
