<script setup lang="ts">
import { ref } from 'vue'
defineProps<{ visible: boolean; name: string; shared: boolean }>()
const emit = defineEmits<{
  'update:name': [value: string]
  'update:shared': [value: boolean]
  confirm: []
  cancel: []
}>()
const nameInput = ref<HTMLInputElement>()
defineExpose({ selectName: () => nameInput.value?.select() })
</script>
<template>
  <a-modal
    role="dialog"
    aria-modal="true"
    :visible="visible"
    title="另存为.."
    width="min(550px, calc(100vw - 24px))"
    ok-text="确定"
    cancel-text="取消"
    @ok="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <label class="querydef-field">
      新的模板名称:
      <input
        ref="nameInput"
        :value="name"
        class="arco-input querydef-name"
        aria-label="新的模板名称"
        maxlength="255"
        @input="emit('update:name', ($event.target as HTMLInputElement).value)"
        @keydown.enter.prevent="emit('confirm')"
        @keydown.esc.prevent="emit('cancel')"
      />
    </label>
    <label class="querydef-shared">
      <input
        :checked="shared"
        type="checkbox"
        @change="emit('update:shared', ($event.target as HTMLInputElement).checked)"
      />
      共享给本公司所有用户（需管理员权限）
    </label>
  </a-modal>
</template>
<style scoped>
.querydef-field {
  display: grid;
  grid-template-columns: 110px minmax(0, 1fr);
  align-items: center;
  margin-bottom: 10px;
}
.querydef-name {
  width: 100%;
}
</style>
