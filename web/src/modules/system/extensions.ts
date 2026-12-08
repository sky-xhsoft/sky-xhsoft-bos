import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  'foundation-actions': defineAsyncComponent(() => import('./FoundationActions.vue')),
  'foundation-fields': defineAsyncComponent(() => import('./FoundationForm.vue')),
}
