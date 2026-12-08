<script setup lang="ts">
import type { Model } from '../../api'
import EditModeToggle from './EditModeToggle.vue'
defineProps<{
  compact?: boolean
  canEdit?: boolean
  model?: Model
  editing: boolean
  dirtyCount: number
  saving: boolean
  selectedCount: number
  total: number
}>()
const emit = defineEmits<{
  toggleEditing: []
  search: []
  configure: []
  favorite: []
  create: []
  save: []
  cancel: []
  remove: []
  refresh: []
}>()
</script>
<template>
  <!-- No separate 列表布局 selector (2026-11-14): views switch in 配置 → 切换视图 (qlc.jsp). -->
  <div
    class="template-toolbar"
    :class="{ 'toolbar-with-quick-search': !!$slots.quick, 'toolbar-detail': compact }"
  >
    <div
      v-for="group in compact ? ['record', 'query'] : ['query', 'record']"
      :key="group"
      :class="group === 'query' ? 'toolbar-query-actions' : 'toolbar-record-actions'"
    >
      <template v-if="group === 'query'">
        <slot name="quick">
          <a-button @click="emit('search')">查找</a-button>
        </slot>
        <a-button @click="emit('configure')">配置</a-button>
        <a-button @click="emit('favorite')">☆ 收藏夹</a-button>
        <!-- SYS_ACTION 列表按钮 follow 收藏夹 (user, 2026-11-14). -->
        <slot v-if="!compact" name="actions" />
        <span class="toolbar-counts">
          <span class="selection-note">共 {{ total }} 条</span>
          ·
          <span class="selected-count">已选 {{ selectedCount }} 条</span>
        </span>
        <a-button v-if="!compact && dirtyCount" :disabled="saving" @click="emit('cancel')">
          取消修改
        </a-button>
      </template>
      <template v-else>
        <a-button v-if="model?.mask.includes('A')" type="primary" @click="emit('create')">
          ＋ 新增
        </a-button>
        <a-button
          v-if="model?.mask.includes('M') || (model?.mask.includes('A') && dirtyCount > 0)"
          :disabled="!editing || !dirtyCount"
          :loading="saving"
          :aria-label="'保存修改' + (dirtyCount ? ' (' + dirtyCount + ')' : '')"
          :title="editing ? '保存列表修改' : '请先切换到编辑模式'"
          @click="emit('save')"
        >
          保存
        </a-button>
        <a-button
          v-if="model?.mask.includes('D')"
          status="danger"
          :disabled="!selectedCount"
          @click="emit('remove')"
        >
          删除
        </a-button>
        <a-button @click="emit('refresh')">刷新</a-button>
        <slot name="more" />
        <slot v-if="compact" name="actions" />
        <a-button v-if="compact && dirtyCount" :disabled="saving" @click="emit('cancel')">
          取消修改
        </a-button>
        <EditModeToggle
          v-if="compact && canEdit"
          :editing="editing"
          @toggle="emit('toggleEditing')"
        />
      </template>
    </div>
    <slot name="extension" />
  </div>
</template>

<style scoped>
/* Child quick search replaces the list search button, before 配置 / 收藏夹.
   Allow only this toolbar to wrap; the regular list keeps its existing layout. */
body .template-toolbar.toolbar-with-quick-search {
  flex-wrap: wrap;
  overflow: visible;
}
body .toolbar-with-quick-search .toolbar-query-actions,
body .toolbar-with-quick-search .toolbar-record-actions {
  flex-wrap: wrap;
  min-width: 0;
  max-width: 100%;
}
body .toolbar-with-quick-search .toolbar-query-actions {
  flex: 1 1 auto;
}
/* Detail order is also DOM/tab order, including when no quick-search fields exist. */
body .template-toolbar.toolbar-detail {
  flex-wrap: wrap;
  overflow: visible;
}
body .toolbar-detail .toolbar-record-actions,
body .toolbar-detail .toolbar-query-actions {
  flex-wrap: wrap;
  min-width: 0;
  max-width: 100%;
}
body .toolbar-detail .toolbar-record-actions {
  margin-left: 0;
}
body .toolbar-detail .toolbar-query-actions {
  flex: 0 1 auto;
  margin-left: auto;
  justify-content: flex-end;
}
body .toolbar-detail :deep(.b-action-bar) {
  flex-wrap: wrap;
  min-width: 0;
  max-width: 100%;
}
@media (max-width: 700px) {
  body .toolbar-detail .toolbar-query-actions {
    flex-basis: 100%;
  }
}
</style>
