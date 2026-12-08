import { defineAsyncComponent, type Component } from 'vue'
import { ReportPage, legacyReportID } from '../modules/report/views'

export const DataPage = defineAsyncComponent(() => import('./DataPage.vue'))

// Only bundled components can be mounted. The published page chooses a key.
const modules = import.meta.glob<{ pageComponents?: Record<string, Component> }>(
  '../modules/*/views.ts',
  { eager: true },
)
const components: Map<string, Component> = new Map<string, Component>([
  [
    'page:managed',
    defineAsyncComponent(() => import('../modules/catalog/ManagedNavigationPage.vue')),
  ],
  [
    'page:system-commands',
    defineAsyncComponent(() => import('../modules/catalog/SystemCommands.vue')),
  ],
  ['page:portal', defineAsyncComponent(() => import('../modules/listops/PortalPage.vue'))],
])
for (const module of Object.values(modules)) {
  for (const [key, component] of Object.entries(module.pageComponents ?? {})) {
    if (components.has(key)) throw new Error(`重复组件注册：${key}`)
    components.set(key, component)
  }
}

export function resolvePageComponent(key?: string): Component | undefined {
  return key ? components.get(key) : undefined
}

export function resolveTableView(table: string): Component {
  return legacyReportID(table) ? ReportPage : DataPage
}
