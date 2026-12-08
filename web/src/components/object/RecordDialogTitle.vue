<script setup lang="ts">
defineProps<{ path: string | boolean; label?: string; id: number | null; viewOnly: boolean }>()
</script>
<template>
  <div class="object-title">
    <span class="object-path">{{ path }} / {{ label }}</span>
    <h1>{{ id === null ? '新增' : viewOnly ? '查看' : '编辑' }}{{ label }}</h1>
    <a-tag v-if="id" color="arcoblue"># {{ id }}</a-tag>
    <slot name="maximize" />
  </div>
</template>
