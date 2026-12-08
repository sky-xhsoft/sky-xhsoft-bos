<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue'
import ContainerEntryContent from './ContainerEntryContent.vue'
import {
  OPEN_CONTAINER_EVENT,
  useContainerHost,
  type ContainerEntry,
  type ContainerScheduler,
  type OpenContainerRequest,
} from '../../router/containerHost'

const props = defineProps<{
  scheduler?: ContainerScheduler
}>()

const injectedHost = useContainerHost()
const host = computed(() => props.scheduler ?? injectedHost)
const entryRefs = new Map<number, { requestClose?: (close: () => void) => void }>()

function setEntryRef(key: number, el: unknown) {
  if (el && typeof el === 'object') {
    entryRefs.set(key, el as { requestClose?: (close: () => void) => void })
  } else {
    entryRefs.delete(key)
  }
}

function entryTitle(entry: ContainerEntry): string {
  if (entry.title) return entry.title
  switch (entry.target.kind) {
    case 'table':
      return entry.target.table
    case 'portal':
      return `门户 ${entry.target.portalId}`
    case 'report':
      return `报表 ${entry.target.reportId}`
    case 'page':
      return entry.target.pageKey
    case 'record':
      return `${entry.target.table} #${entry.target.id}`
    case 'new':
      return `新建 ${entry.target.table}`
  }
}

function requestClose(entry: ContainerEntry) {
  const refInstance = entryRefs.get(entry.key)
  if (typeof refInstance?.requestClose === 'function') {
    refInstance.requestClose(() => host.value.close(entry.key))
  } else {
    host.value.close(entry.key)
  }
}

function onOpenEvent(event: Event) {
  const detail = (event as CustomEvent<OpenContainerRequest>).detail
  if (detail?.url) {
    void host.value.open(detail)
  }
}

onMounted(() => {
  window.addEventListener(OPEN_CONTAINER_EVENT, onOpenEvent)
})

onUnmounted(() => {
  window.removeEventListener(OPEN_CONTAINER_EVENT, onOpenEvent)
  entryRefs.clear()
})
</script>

<template>
  <div class="container-host-root" data-testid="container-host">
    <template v-for="(entry, index) in host.overlays.value" :key="entry.key">
      <a-drawer
        v-if="entry.container === 'drawer-wide' || entry.container === 'drawer-full'"
        :visible="true"
        :width="entry.container === 'drawer-full' ? '90%' : '720px'"
        :drawer-style="{ maxWidth: '100vw', zIndex: 1000 + index * 10 }"
        :mask-closable="false"
        :footer="false"
        :unmount-on-close="false"
        :class="['studio-container-drawer', `studio-container-${entry.container}`]"
        :data-container-key="entry.key"
        :data-container-type="entry.container"
        @cancel="requestClose(entry)"
      >
        <template #title>
          <div class="container-host-title">
            <span>{{ entryTitle(entry) }}</span>
            <a-tag v-if="host.overlays.value.length > 1" size="small" color="arcoblue">
              第 {{ index + 1 }} / {{ host.overlays.value.length }} 层
            </a-tag>
          </div>
        </template>
        <slot name="entry" :entry="entry" :close="() => requestClose(entry)">
          <ContainerEntryContent
            :entry="entry"
            :title="entryTitle(entry)"
            :set-ref="(el) => setEntryRef(entry.key, el)"
            @close="host.close(entry.key)"
          />
        </slot>
      </a-drawer>

      <a-modal
        v-else-if="entry.container === 'modal'"
        :visible="true"
        :width="640"
        :modal-style="{ maxWidth: 'calc(100vw - 24px)', zIndex: 1000 + index * 10 }"
        :mask-closable="false"
        :footer="false"
        :unmount-on-close="false"
        modal-class="studio-container-modal"
        :data-container-key="entry.key"
        :data-container-type="entry.container"
        @cancel="requestClose(entry)"
      >
        <template #title>
          <div class="container-host-title">
            <span>{{ entryTitle(entry) }}</span>
          </div>
        </template>
        <slot name="entry" :entry="entry" :close="() => requestClose(entry)">
          <ContainerEntryContent
            :entry="entry"
            :title="entryTitle(entry)"
            :set-ref="(el) => setEntryRef(entry.key, el)"
            @close="host.close(entry.key)"
          />
        </slot>
      </a-modal>
    </template>
  </div>
</template>

<style scoped>
.container-host-title {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
