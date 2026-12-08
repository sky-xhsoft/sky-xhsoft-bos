<script setup lang="ts">
import { IconFullscreen, IconFullscreenExit } from '@arco-design/web-vue/es/icon'
import { useDialogMaximize } from '../../composables/useDialogMaximize'
const { maximized, toggle } = useDialogMaximize()
</script>
<template>
  <button
    type="button"
    class="dialog-max-button"
    :aria-label="maximized ? '还原窗口' : '放大窗口'"
    :title="maximized ? '还原窗口' : '放大窗口'"
    :aria-pressed="maximized"
    @click.stop="toggle"
  >
    <IconFullscreenExit v-if="maximized" />
    <IconFullscreen v-else />
  </button>
</template>
