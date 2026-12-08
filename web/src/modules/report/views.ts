import { defineAsyncComponent } from 'vue'

export const ReportPage = defineAsyncComponent(() => import('./ReportPage.vue'))

// Compatibility with saved links and menus from earlier publications.
export function legacyReportID(key: string) {
  const match = /^ba_report_([1-9]\d*)$/.exec(key)
  return match ? Number(match[1]) : undefined
}
