import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  'config-cache': defineAsyncComponent(() => import('./ConfigActions.vue')),
  'download-tools': defineAsyncComponent(() => import('../portal/DownloadTools.vue')),
}

// The components a portal component block (门户区块, type 组件) may name. The
// server keeps the same list in meta.PortalBlockComponents and rejects a
// publication whose block names any other key.
export const portalBlockComponents = {
  inbox: defineAsyncComponent(() => import('../workflow/InboxWidget.vue')),
  favorites: defineAsyncComponent(() => import('../favorites/FavoritesWidget.vue')),
  exports: defineAsyncComponent(() => import('./ExportDirectoryCard.vue')),
}
