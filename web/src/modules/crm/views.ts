import { defineAsyncComponent } from 'vue'

export const pageComponents = {
  'crm:home': defineAsyncComponent(() => import('./CrmHome.vue')),
  'crm:board': defineAsyncComponent(() => import('./OpportunityBoard.vue')),
}
