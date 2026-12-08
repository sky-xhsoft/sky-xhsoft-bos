import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  'ba-definition': defineAsyncComponent(() => import('./DefinitionAction.vue')),
  'ba-template-fields': defineAsyncComponent(() => import('./TemplateFields.vue')),
}
