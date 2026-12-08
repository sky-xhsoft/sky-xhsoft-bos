<script setup lang="ts">
defineProps<{
  embedded?: boolean
  width?: string | number
  modalStyle?: Record<string, string>
  title?: string
  modalClass?: string | unknown[]
}>()

const emit = defineEmits<{ cancel: [] }>()
</script>

<template>
  <section v-if="embedded" class="embedded-record-surface">
    <header class="embedded-record-head">
      <slot name="title" />
    </header>
    <div class="embedded-record-body">
      <slot />
    </div>
    <footer class="embedded-record-footer">
      <slot name="footer" />
    </footer>
  </section>
  <a-modal
    v-else
    role="dialog"
    aria-modal="true"
    :visible="true"
    :width="width"
    :modal-style="modalStyle"
    :title="title"
    :footer="true"
    :mask-closable="false"
    :modal-class="modalClass"
    @cancel="emit('cancel')"
  >
    <template #title>
      <slot name="title" />
    </template>
    <slot />
    <template #footer>
      <slot name="footer" />
    </template>
  </a-modal>
</template>

<style scoped>
.embedded-record-surface {
  display: flex;
  flex-direction: column;
  gap: 12px;
  background: #ffffff;
  border: 1px solid var(--border, #e5eaf1);
  border-radius: 6px;
  padding: 16px;
}
.embedded-record-head {
  border-bottom: 1px solid var(--border, #e5eaf1);
  padding-bottom: 10px;
}
.embedded-record-body {
  min-width: 0;
}
.embedded-record-footer {
  border-top: 1px solid var(--border, #e5eaf1);
  padding-top: 10px;
}
</style>
