import type { NavigationTarget } from '../api'
import { normalizePageKey } from '../router/urlProtocol'
import { resolvePageComponent } from './registry'

export function resolveTablePage(url?: string, target?: NavigationTarget) {
  if (!url) return
  const key = normalizePageKey(url.split('?', 1)[0] ?? '')
  const routed = /^(report|portal|table):/.test(key) || key === 'page:managed'
  if (routed && !target?.table) return
  const component = resolvePageComponent(routed ? 'page:managed' : key)
  if (component) return { component, routed, showTableHeader: key === 'page:system-commands' }
}
