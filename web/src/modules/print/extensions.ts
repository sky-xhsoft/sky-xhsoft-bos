import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  'bc-report-file': defineAsyncComponent(() => import('./ReportFile.vue')),
}
