<script setup lang="ts">
import type { FieldGroup } from '../../api'
import ObjectFields from './ObjectFields.vue'
defineProps<{
  readonly?: boolean
  columns?: number
  groups: FieldGroup[]
  isNew: boolean
  dirty: boolean
  fold?: boolean
}>()
const form = defineModel<Record<string, unknown>>({ required: true })
const emit = defineEmits<{ save: []; dirty: []; jump: [table: string, id: number] }>()
</script>
<template>
  <div class="object-card" :style="{ '--b-object-cols': Math.min(4, Math.max(1, columns ?? 4)) }">
    <div class="object-card-title">
      <span>对象信息</span>
      <small>带 * 为必填项</small>
    </div>
    <form
      class="object-form"
      @submit.prevent
      @keydown.ctrl.s.prevent="emit('save')"
      @keydown.meta.s.prevent="emit('save')"
    >
      <slot>
        <ObjectFields
          v-model="form"
          :groups="groups"
          :readonly="readonly"
          :is-new="isNew"
          :fold="fold"
          @dirty="emit('dirty')"
          @jump="(table, id) => emit('jump', table, id)"
        >
          <template v-if="$slots.action" #action="bindings">
            <slot name="action" v-bind="bindings" />
          </template>
          <template
            v-for="name in Object.keys($slots).filter((key) => key.startsWith('field-'))"
            :key="name"
            #[name]="bindings"
          >
            <slot :name="name" v-bind="bindings" />
          </template>
        </ObjectFields>
      </slot>
    </form>
  </div>
</template>
