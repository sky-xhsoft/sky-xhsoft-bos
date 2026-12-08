import { inject, ref, type InjectionKey, type Ref } from 'vue'
import {
  parseNavUrl,
  resolveUrlPlaceholders,
  toRouteLocation,
  type ContainerType,
  type ParsedNavTarget,
  type PlaceholderContext,
} from '../router/urlProtocol'

export type OverlayContainerType = Extract<ContainerType, 'drawer-wide' | 'drawer-full' | 'modal'>

export interface ContainerEntry {
  key: number
  rawUrl: string
  resolvedUrl: string
  container: OverlayContainerType
  target: ParsedNavTarget
  title?: string
  appKey: string
  onClose?: string
  onRefresh?: () => void
  onClosed?: () => void
}

export interface OpenContainerRequest {
  url: string
  container?: ContainerType
  title?: string
  appKey?: string
  context?: PlaceholderContext
  onRefresh?: () => void
  onClose?: () => void
}

export interface ContainerScheduler {
  overlays: Ref<ContainerEntry[]>
  open: (request: OpenContainerRequest) => Promise<ContainerEntry | undefined>
  close: (key?: number) => void
  clear: () => void
}

export const containerHostKey: InjectionKey<ContainerScheduler> = Symbol('studio-container-host')

const OPEN_CONTAINER_EVENT = 'xhsky-open-container'
const REFRESH_CONTAINER_EVENT = 'xhsky-container-refresh'

export function createContainerScheduler(options?: {
  navigate?: (path: string) => Promise<unknown> | unknown
  openBlank?: (href: string) => void
  defaultAppKey?: () => string
}): ContainerScheduler {
  const overlays = ref<ContainerEntry[]>([])
  let nextKey = 1

  async function open(request: OpenContainerRequest): Promise<ContainerEntry | undefined> {
    const container: ContainerType = request.container ?? 'drawer-wide'
    const appKey = request.appKey ?? options?.defaultAppKey?.() ?? 'default'
    const resolvedUrl = resolveUrlPlaceholders(request.url, request.context).trim()

    if (!resolvedUrl) {
      throw new Error('打开容器的导航地址不能为空')
    }

    // External http(s) or direct path URLs for blank / push-route.
    if (/^https?:\/\//i.test(resolvedUrl)) {
      if (container === 'blank') {
        const opener =
          options?.openBlank ??
          ((href: string) => window.open(href, '_blank', 'noopener,noreferrer'))
        opener(resolvedUrl)
        return undefined
      }
      throw new Error(`外部链接仅支持 blank 容器打开：${resolvedUrl}`)
    }

    if (resolvedUrl.startsWith('/')) {
      if (container === 'blank') {
        const opener =
          options?.openBlank ??
          ((href: string) => window.open(href, '_blank', 'noopener,noreferrer'))
        opener(resolvedUrl)
        return undefined
      }
      if (container === 'push-route') {
        if (options?.navigate) {
          await options.navigate(resolvedUrl)
        } else {
          window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: resolvedUrl }))
        }
        return undefined
      }
    }

    const target = parseNavUrl(resolvedUrl)

    if (container === 'blank') {
      const href = toRouteLocation(target, appKey)
      const opener =
        options?.openBlank ?? ((path: string) => window.open(path, '_blank', 'noopener,noreferrer'))
      opener(href)
      return undefined
    }

    if (container === 'push-route') {
      const routePath = toRouteLocation(target, appKey)
      if (options?.navigate) {
        await options.navigate(routePath)
      } else {
        window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: resolvedUrl }))
      }
      return undefined
    }

    const onClose = target.kind === 'new' ? target.onClose : undefined
    const entry: ContainerEntry = {
      key: nextKey++,
      rawUrl: request.url,
      resolvedUrl,
      container,
      target,
      title: request.title,
      appKey,
      onClose,
      onRefresh: request.onRefresh,
      onClosed: request.onClose,
    }
    overlays.value = [...overlays.value, entry]
    return entry
  }

  function close(key?: number) {
    if (!overlays.value.length) return
    const index =
      key === undefined
        ? overlays.value.length - 1
        : overlays.value.findIndex((entry) => entry.key === key)
    if (index < 0) return

    const [removed] = overlays.value.splice(index, 1)
    overlays.value = [...overlays.value]
    if (!removed) return

    if (removed.onClose === 'refresh') {
      removed.onRefresh?.()
      if (typeof window !== 'undefined') {
        window.dispatchEvent(
          new CustomEvent(REFRESH_CONTAINER_EVENT, {
            detail: { target: removed.target, url: removed.resolvedUrl },
          }),
        )
      }
    }
    removed.onClosed?.()
  }

  function clear() {
    overlays.value = []
  }

  return { overlays, open, close, clear }
}

const defaultScheduler = createContainerScheduler()

export function useContainerHost(): ContainerScheduler {
  return inject(containerHostKey, defaultScheduler)
}

export function dispatchOpenContainer(request: OpenContainerRequest) {
  if (typeof window === 'undefined') return
  window.dispatchEvent(new CustomEvent(OPEN_CONTAINER_EVENT, { detail: request }))
}

export { OPEN_CONTAINER_EVENT, REFRESH_CONTAINER_EVENT }
