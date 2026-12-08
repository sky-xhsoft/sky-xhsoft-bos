<script setup lang="ts">
import { computed, onMounted, ref, defineAsyncComponent } from 'vue'
import { useCloseScope } from './closeScope'
import { useObjectEditor } from '../../composables/useObjectEditor'
const ObjectForm = defineAsyncComponent(() => import('../object/ObjectForm.vue'))
const returning = ref(false)
const props = defineProps<{ table: string }>()
const emit = defineEmits<{ close: []; created: [id: number] }>()
const { current, model, form, groups, error, loading, saving, dirty, requestOpen, save, back } =
  useObjectEditor()
const browsing = computed(() => !!current.value && current.value.id !== null && !returning.value)
onMounted(() => requestOpen(props.table, null))
async function create() {
  if (saving.value || returning.value || browsing.value) return
  if (await save()) {
    returning.value = true
    emit('created', current.value!.id!)
  }
}
const { requestClose } = useCloseScope(
  () => dirty.value,
  () => loading.value || saving.value || returning.value,
)
function close() {
  requestClose(() => emit('close'))
}
</script>
<template>
  <a-modal
    :visible="true"
    :title="(browsing ? '查看' : '新增') + (model?.label ?? '')"
    width="var(--density-dialog-record-width)"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    modal-class="reference-create-modal record-modal"
    @cancel="close"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-spin :loading="loading" class="record-content" style="width: 100%">
      <ObjectForm
        v-if="model"
        v-model="form"
        :groups="groups"
        :is-new="current?.id === null"
        :readonly="browsing || returning || loading || saving"
        :dirty="dirty"
        @dirty="dirty = true"
        @save="create"
        @jump="(table, id) => requestOpen(table, id, undefined, true)"
      />
    </a-spin>
    <template #footer>
      <div class="dialog-actions">
        <div class="dialog-secondary">
          <a-button v-if="browsing" :disabled="saving || loading" @click="back">
            返回新增表单
          </a-button>
        </div>
        <a-button :disabled="saving || returning || loading" @click="close">取消</a-button>
        <a-button
          v-if="!browsing"
          type="primary"
          :loading="saving || returning || loading"
          @click="create"
        >
          保存并返回
        </a-button>
      </div>
    </template>
  </a-modal>
</template>
