<script setup lang="ts">
import type { Model, ObjectView } from '../../api'
defineProps<{
  returning?: boolean
  readonly?: boolean
  copyDisabled?: boolean
  copyEnabled?: boolean
  footerClose?: boolean
  model?: Model
  current: ObjectView
  saving: boolean
  loading: boolean
}>()
const emit = defineEmits<{ edit: []; save: []; copy: []; remove: []; refresh: []; close: [] }>()
</script>
<template>
  <div class="object-toolbar" aria-label="对象操作">
    <a-button v-if="returning" :disabled="saving" @click="emit('close')">← 返回</a-button>
    <a-button
      v-if="!readonly && model?.mask.includes(current.id === null ? 'A' : 'M')"
      type="primary"
      :loading="saving"
      :disabled="loading"
      @click="emit('save')"
    >
      保存
    </a-button>
    <slot name="after-save" />
    <a-button
      v-if="!readonly && current.id && model?.mask.includes('D')"
      status="danger"
      aria-label="删除对象"
      :disabled="loading || saving"
      @click="emit('remove')"
    >
      删除
    </a-button>
    <a-button v-if="readonly && model?.mask.includes('M')" @click="emit('edit')">进入编辑</a-button>
    <a-button
      v-if="copyEnabled && !readonly && current.id && model?.mask.includes('A')"
      :disabled="loading || saving || copyDisabled"
      @click="emit('copy')"
    >
      复制
    </a-button>
    <a-button :disabled="loading || saving" @click="emit('refresh')">刷新</a-button>
    <slot />
    <!-- 关闭 follows 更多 (2026-11-14); next / previous stay on the right. -->
    <a-button v-if="!footerClose" :disabled="saving" @click="emit('close')">关闭</a-button>
    <slot name="navigation" />
  </div>
</template>
