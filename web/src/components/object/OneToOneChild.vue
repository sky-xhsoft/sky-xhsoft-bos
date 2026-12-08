<script setup lang="ts">
import { inject, provide } from 'vue'
import { fieldActionContext } from './fieldActionContext'
import type { ParentRecord, Tab } from '../../api'
import { useOneToOneChild } from '../../composables/useOneToOneChild'
import ObjectForm from './ObjectForm.vue'
const props = defineProps<{ relation: Tab; parent: ParentRecord; readonly?: boolean }>()
const emit = defineEmits<{ loaded: [total: number]; jump: [table: string, id: number] }>()
const {
  model,
  form,
  groups,
  logGroups,
  dirty,
  error,
  loading,
  viewOnly,
  finding,
  busy,
  isNew,
  locked,
  canSave,
  canCreate,
  canDelete,
  found,
  save,
  validate,
  create,
  cancel,
  remove,
  load,
} = useOneToOneChild(props, (total) => emit('loaded', total))
const parentActions = inject(fieldActionContext, undefined)
provide(fieldActionContext, { ...parentActions, dirty: () => dirty.value, save, refresh: load })
defineExpose({ hasDirty: () => dirty.value, validate, save })
</script>

<template>
  <section class="one-to-one-child" :aria-label="relation.label" :aria-busy="busy">
    <div class="one-to-one-heading">
      <strong>{{ relation.label }}</strong>
      <span>一对一关联</span>
    </div>
    <a-alert v-if="error" type="error" role="alert">{{ error }}</a-alert>
    <a-spin v-if="finding || loading" tip="正在读取关联档案" />
    <template v-else-if="found">
      <div class="one-to-one-actions">
        <a-button
          v-if="viewOnly && !readonly && !locked && model?.mask.includes('M')"
          :disabled="busy"
          @click="viewOnly = false"
        >
          进入编辑
        </a-button>
        <a-button v-if="canSave" type="primary" :disabled="busy || !dirty" @click="save">
          保存{{ relation.label }}
        </a-button>
        <a-button v-if="dirty" :disabled="busy" @click="cancel">取消修改</a-button>
        <a-button v-if="canDelete" status="danger" :disabled="busy || dirty" @click="remove">
          删除{{ relation.label }}
        </a-button>
        <span v-if="dirty" role="status">有未保存的修改，也可随主对象保存</span>
      </div>
      <ObjectForm
        v-model="form"
        :groups="[...groups, ...logGroups]"
        :readonly="!canSave || busy"
        :is-new="isNew"
        :dirty="dirty"
        :columns="2"
        @dirty="dirty = true"
        @save="save"
        @jump="(table, id) => emit('jump', table, id)"
      />
    </template>
    <div v-else-if="!error" class="one-to-one-empty">
      <p>暂无{{ relation.label }}</p>
      <a-button v-if="canCreate" type="primary" @click="create">新建{{ relation.label }}</a-button>
    </div>
    <a-button v-else :disabled="busy" @click="load">重新读取</a-button>
  </section>
</template>

<style scoped>
.one-to-one-child {
  display: grid;
  gap: var(--density-gap);
  min-width: 0;
}
.one-to-one-heading,
.one-to-one-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--density-gap);
}
.one-to-one-heading > span,
.one-to-one-actions > span {
  color: var(--color-text-3);
  font-size: var(--density-font);
}
.one-to-one-empty {
  padding: var(--density-small);
  text-align: center;
  color: var(--color-text-2);
}
</style>
