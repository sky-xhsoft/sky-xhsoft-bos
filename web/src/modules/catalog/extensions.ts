import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  'validation-rules': defineAsyncComponent(() => import('./FieldSettings.vue')),
  'table-sql': defineAsyncComponent(() => import('./TableSqlChild.vue')),
  'identity-management': defineAsyncComponent(() => import('./ObjectManagement.vue')),
  'layout-settings': defineAsyncComponent(() => import('./FormSettings.vue')),
  'sequence-preview': defineAsyncComponent(() => import('./RuntimeTools.vue')),
}
