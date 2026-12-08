<script setup lang="ts">
// 消息中心 (2026-11-14, user: the workflow messages / notices were too crude; chose the top
// bar panel). Three tabs — 待我审批 / 工作流通知 / 后台任务 — with readable titles, unread
// dots, a click that opens the approval or the document, 全部标为已读 and 查看全部 (a centered
// dialog with the full history). New items raise one card at the bottom right (several merged),
// cleared when the panel opens.
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { IconNotification } from '@arco-design/web-vue/es/icon'
import NotificationItemList from './NotificationItemList.vue'
import { feedTabs } from './notificationTabs'
import { useNotificationFeed } from './useNotificationFeed'
import { useNotificationCards } from './useNotificationCards'
import type { NotificationItem as Item } from './notificationTypes'
const DataPage = defineAsyncComponent(() => import('../../views/DataPage.vue'))
const record = ref<{ table: string; id: number }>()
const AuditDialog = defineAsyncComponent(() => import('../workflow/AuditDialog.vue'))
const panel = ref(false)
const all = ref(false)
const tab = ref('approval')
const audit = ref<{ phaseId?: number; table?: string; documentId?: number }>()
const { feed, loading, error, unread, load, markRead, markAll } = useNotificationFeed(
  all,
  (result) => cards.announce(result),
)
const tabs = computed(() => feedTabs(feed.value.sources))
watch(tabs, (values) => {
  if (values.length && !values.some((value) => (value.category_key ?? value.key) === tab.value))
    tab.value = values[0]!.category_key ?? values[0]!.key
})
const cards = useNotificationCards(() => panel.value || all.value)
async function openItem(item: Item) {
  await markRead([item.key]).catch(() => undefined)
  if (item.open_record && item.table && item.document_id) {
    panel.value = all.value = false
    record.value = { table: item.table, id: item.document_id }
  } else if (item.category === 'approval' && item.phase_id) {
    panel.value = false
    audit.value = { phaseId: item.phase_id }
  } else if (item.category === 'workflow' && item.table && item.document_id) {
    panel.value = false
    audit.value = { table: item.table, documentId: item.document_id }
  }
}
function openAll() {
  panel.value = false
  all.value = true
  void load(200)
}
function closeAudit() {
  audit.value = undefined
  void load(all.value ? 200 : 20)
}
function relative(time: string) {
  const at = new Date(time)
  const diff = (Date.now() - at.getTime()) / 1000
  if (Number.isNaN(diff)) return ''
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400 && at.getDate() === new Date().getDate())
    return at.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false })
  return at.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}
watch(all, (open) => {
  if (open) cards.clear()
})
watch(panel, (open) => {
  if (!open) return
  cards.clear()
  void load(20)
})
</script>
<template>
  <a-trigger
    v-model:popup-visible="panel"
    trigger="click"
    position="br"
    :popup-translate="[0, 8]"
    :unmount-on-close="false"
  >
    <a-button
      type="text"
      size="small"
      class="notification-bell"
      :aria-label="`消息 ${unread} 条未读`"
    >
      <IconNotification class="notification-icon" />
      <span>消息</span>
      <span v-if="unread" class="notification-count">{{ unread > 99 ? '99+' : unread }}</span>
    </a-button>
    <template #content>
      <section class="notification-panel" aria-label="消息面板">
        <header class="notification-head">
          <strong>消息</strong>
          <a-button type="text" size="mini" :disabled="!unread" @click="markAll">
            全部标为已读
          </a-button>
        </header>
        <a-alert v-if="error" type="error">{{ error }}</a-alert>
        <!-- Tabs are the published sources; none are known before the first response. -->
        <a-empty
          v-if="!tabs.length && !error"
          :description="loading ? '加载中…' : '没有启用的通知来源'"
        />
        <a-tabs v-model:active-key="tab" size="small" class="notification-tabs">
          <a-tab-pane v-for="t in tabs" :key="t.category_key ?? t.key">
            <template #title>
              {{ t.title }}
              <span v-if="feed.unread[t.key]" class="notification-count">
                {{ feed.unread[t.key] }}
              </span>
            </template>
            <!-- Refresh relative times with the parent, including when a reload fails. -->
            <NotificationItemList
              v-if="feed[t.key].length"
              :items="feed[t.key]"
              :format-time="(time: string) => relative(time)"
              @open="openItem"
            />
            <a-empty
              v-else
              :description="loading ? '加载中…' : t.empty"
              class="notification-empty"
            />
          </a-tab-pane>
        </a-tabs>
        <footer class="notification-foot">
          <a-button type="text" size="small" long @click="openAll">查看全部 →</a-button>
        </footer>
      </section>
    </template>
  </a-trigger>
  <a-modal
    v-model:visible="all"
    title="消息"
    width="var(--density-dialog-medium)"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :footer="false"
    modal-class="notification-modal"
  >
    <div class="notification-modal-actions">
      <a-button size="small" :disabled="!unread" @click="markAll">全部标为已读</a-button>
      <a-button size="small" :loading="loading" @click="load(200)">刷新</a-button>
    </div>
    <a-tabs v-model:active-key="tab" size="small">
      <a-tab-pane v-for="t in tabs" :key="t.category_key ?? t.key">
        <template #title>
          {{ t.title }}
          <span v-if="feed.unread[t.key]" class="notification-count">{{ feed.unread[t.key] }}</span>
        </template>
        <NotificationItemList
          v-if="feed[t.key].length"
          :items="feed[t.key]"
          :format-time="(time: string) => relative(time)"
          full
          @open="openItem"
        />
        <a-empty v-else :description="t.empty" />
      </a-tab-pane>
    </a-tabs>
  </a-modal>
  <DataPage
    v-if="record"
    :table="record.table"
    :record="record"
    label="来源记录"
    @record-close="record = undefined"
  />
  <AuditDialog
    v-if="audit"
    :phase-id="audit.phaseId"
    :table="audit.table"
    :document-id="audit.documentId"
    @close="closeAudit"
    @changed="load(all ? 200 : 20)"
  />
</template>
<style scoped>
.notification-bell {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.notification-icon {
  font-size: 16px;
}
.notification-panel {
  width: min(420px, calc(100vw - 24px));
  background: var(--color-bg-popup, #fff);
  border: 1px solid var(--color-border-2);
  border-radius: 8px;
  box-shadow: 0 8px 24px rgb(0 0 0 / 12%);
  overflow: hidden;
}
.notification-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px 4px;
}
.notification-head strong {
  font-size: 15px;
}
.notification-tabs :deep(.arco-tabs-nav) {
  padding: 0 12px;
}
.notification-count {
  display: inline-block;
  min-width: 18px;
  margin-left: 4px;
  padding: 0 5px;
  border-radius: 9px;
  background: rgb(var(--danger-6));
  color: #fff;
  font-size: 12px;
  line-height: 18px;
  text-align: center;
}
.notification-empty {
  padding: 28px 0;
}
.notification-error {
  margin: 8px 12px;
}
.notification-foot {
  border-top: 1px solid var(--color-border-2);
  padding: 4px 8px;
}
.notification-modal-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
  margin-bottom: 4px;
}
</style>
