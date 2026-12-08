<script setup lang="ts">
import { computed, inject } from 'vue'
import { extensionContext } from '../../views/extensionContext'
import DuplicateRules from './DuplicateRules.vue'
import FieldCalculations from './FieldCalculations.vue'
import ValidationRules from './ValidationRules.vue'
import ReferenceSourceSettings from './ReferenceSourceSettings.vue'
import './configPanels.css'
defineProps<{ table: string; id: number }>()
const context = inject(extensionContext, undefined)
const owner = computed(() => {
  const id = Number(context?.editor.form.value.sys_table_id)
  return Number.isSafeInteger(id) && id > 0 ? id : undefined
})
function openOwner() {
  if (owner.value) void context?.openObject?.('sys_table', owner.value, 'rules')
}
</script>
<template>
  <div class="config-panels field-config-panels">
    <p>
      字段自己的缺省值、必填、正则、索引及搜索键在基础属性维护。表级规则和共享参数在所属表单「规则与参数」维护。
    </p>
    <p v-if="owner">
      所属表单 #{{ owner }}
      <button v-if="context?.openObject" type="button" @click="openOwner">
        打开所属表单的规则与参数
      </button>
    </p>
    <ReferenceSourceSettings v-if="id > 0" :id="id" :key="id" />
    <ValidationRules :id="id" :key="'validation-' + id" :table="table" />
    <DuplicateRules :id="id" :key="'duplicates-' + id" :table="table" />
    <FieldCalculations :id="id" :key="id" :table="table" />
  </div>
</template>
