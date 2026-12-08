import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  'workflow-actions': defineAsyncComponent(() => import('./WorkflowActions.vue')),
  'workflow-fields': defineAsyncComponent(() => import('./WorkflowForm.vue')),
}
