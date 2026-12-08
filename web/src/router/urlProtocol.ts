import type { NavigationTarget } from '../api'

export type ContainerType = 'drawer-wide' | 'drawer-full' | 'push-route' | 'modal' | 'blank'

export interface PlaceholderContext {
  id?: string | number | null
  accountId?: string | number | null
  selectedIds?: Array<string | number>
  userId?: string | number | null
  record?: Record<string, unknown>
}

export type ParsedNavTarget =
  | {
      kind: 'table'
      table: string
      layout?: string | number
      layoutKey?: string
      layoutId?: number
      filter?: Record<string, string>
      alias?: 'list'
    }
  | {
      kind: 'portal'
      portalId: string
      id?: number
    }
  | {
      kind: 'report'
      reportId: number
      boundTemplate: boolean
    }
  | {
      kind: 'page'
      pageKey: string
      namespace: string
      name: string
      props: Record<string, unknown>
      normalizedFromCustom: boolean
    }
  | {
      kind: 'record'
      table: string
      id: number | string
      tab?: string
    }
  | {
      kind: 'new'
      table: string
      defaults: Record<string, unknown>
      onClose?: string
    }

const NAV_URL_PATTERN = /^([a-z][a-z0-9_-]*):([^?]*)(?:\?(.*))?$/
const IDENT_PATTERN = /^[a-z][a-z0-9_]{0,62}$/
const PAGE_PART_PATTERN = /^[a-z][a-z0-9_-]*$/
const PROP_NAME_PATTERN = /^[a-z][a-zA-Z0-9_]*$/
const POSITIVE_INT_PATTERN = /^[1-9]\d*$/
const PORTAL_SLUG_PATTERN = /^(?:[1-9]\d*|[a-zA-Z][a-zA-Z0-9_-]*)$/
const RECORD_ID_PATTERN = /^(?:[1-9]\d*|[a-zA-Z][a-zA-Z0-9_-]*)$/
const SCALAR_INT_PATTERN = /^(?:0|-?[1-9]\d{0,14})$/

const RESERVED_SCHEMES = new Set([
  'http',
  'https',
  'javascript',
  'vbscript',
  'data',
  'file',
  'mailto',
  'ftp',
  'blob',
  'about',
  'command',
  'edit',
  'url',
])

const RESERVED_PROPS = new Set([
  'constructor',
  'prototype',
  '__proto__',
  'ref',
  'key',
  'is',
  'class',
  'style',
  'innerHTML',
  'textContent',
  'target',
  'label',
  'ref_for',
  'ref_key',
])

const UNSAFE_KEYS = new Set(['__proto__', 'constructor', 'prototype'])

function scalarText(value: unknown): string {
  if (value === null || value === undefined) return ''
  return String(value)
}

/**
 * Substitute supported runtime placeholders (`$ID$`, `$ACCOUNT_ID$`,
 * `$SELECTED_IDS$`, `$USER_ID$`) into a protocol URL or target string.
 */
export function resolveUrlPlaceholders(raw: string, context: PlaceholderContext = {}): string {
  if (!raw || !raw.includes('$')) return raw
  const idValue = context.id ?? (context.record?.id as string | number | null | undefined)
  const accountValue =
    context.accountId ?? (context.record?.account_id as string | number | null | undefined)
  const selectedValue = context.selectedIds?.length
    ? context.selectedIds.map((item) => String(item)).join(',')
    : ''
  const userValue = context.userId

  const replacements: Record<string, string> = {
    $ID$: scalarText(idValue),
    $ACCOUNT_ID$: scalarText(accountValue),
    $SELECTED_IDS$: selectedValue,
    $USER_ID$: scalarText(userValue),
  }
  return raw.replace(
    /\$(ID|ACCOUNT_ID|SELECTED_IDS|USER_ID)\$/g,
    (token) => replacements[token] ?? '',
  )
}

/** Normalize `custom:<ns>:<name>` page alias to `<ns>:<name>`. */
export function normalizePageKey(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed.startsWith('custom:')) return trimmed
  const rest = trimmed.slice('custom:'.length)
  const base = rest.split('?', 1)[0] ?? ''
  return base.includes(':') ? rest : trimmed
}

function parseScalarValue(value: string): string | number | boolean {
  if (SCALAR_INT_PATTERN.test(value)) {
    const parsed = Number(value)
    if (Number.isSafeInteger(parsed)) return parsed
  }
  if (value === 'true') return true
  if (value === 'false') return false
  return value
}

function decodePart(raw: string): string {
  return decodeURIComponent(raw.replace(/\+/g, ' '))
}

function parseQueryParams(
  query: string | undefined,
  hasQuestionMark: boolean,
): Map<string, string> {
  const params = new Map<string, string>()
  if (!query) {
    if (hasQuestionMark) throw new Error('参数为空')
    return params
  }
  for (const part of query.split('&')) {
    const eq = part.indexOf('=')
    if (eq <= 0) throw new Error(`参数格式无效：${part}`)
    const key = decodePart(part.slice(0, eq))
    const value = decodePart(part.slice(eq + 1))
    if (!key || /[[\]{}]/.test(key) || UNSAFE_KEYS.has(key)) {
      throw new Error(`参数格式无效：${part}`)
    }
    if (params.has(key)) throw new Error(`参数只能是标量：${key} 重复`)
    params.set(key, value)
  }
  return params
}

/** Parse a unified v2 navigation/action URL into a typed target object. */
export function parseNavUrl(raw: string, context?: PlaceholderContext): ParsedNavTarget {
  const substituted = context ? resolveUrlPlaceholders(raw, context) : raw
  const trimmed = substituted.trim()
  if (!trimmed) throw new Error('导航地址不能为空')

  let normalizedFromCustom = false
  let candidate = trimmed
  if (candidate.startsWith('custom:')) {
    const rest = candidate.slice('custom:'.length)
    const head = rest.split('?', 1)[0] ?? ''
    if (head.includes(':')) {
      candidate = rest
      normalizedFromCustom = true
    }
  }

  const match = NAV_URL_PATTERN.exec(candidate)
  if (!match) throw new Error(`无效的导航协议地址：${trimmed}`)

  const scheme = match[1]!
  const name = match[2]!
  const query = match[3]
  if (RESERVED_SCHEMES.has(scheme)) {
    throw new Error(`不支持的内部导航协议：${scheme}`)
  }

  const params = parseQueryParams(query, candidate.includes('?'))

  if (scheme === 'table' || scheme === 'list') {
    const table = name.toLowerCase()
    if (!IDENT_PATTERN.test(table)) throw new Error(`${scheme}: 后须为有效的表单名`)
    const filter: Record<string, string> = {}
    let layout: string | number | undefined
    let layoutKey: string | undefined
    let layoutId: number | undefined

    for (const [k, v] of params.entries()) {
      if (k === 'layout') {
        if (!v || /\s/.test(v)) throw new Error('layout 参数不能为空或包含空白')
        layoutKey = v
        if (POSITIVE_INT_PATTERN.test(v)) {
          layoutId = Number(v)
          layout = layoutId
        } else {
          layout = v
        }
      } else {
        if (!IDENT_PATTERN.test(k.toLowerCase())) {
          throw new Error(`不支持的参数：${k}`)
        }
        filter[k.toLowerCase()] = v
      }
    }

    return {
      kind: 'table',
      table,
      ...(layout !== undefined ? { layout, layoutKey } : {}),
      ...(layoutId !== undefined ? { layoutId } : {}),
      ...(Object.keys(filter).length ? { filter } : {}),
      ...(scheme === 'list' ? { alias: 'list' as const } : {}),
    }
  }

  if (scheme === 'portal') {
    if (!PORTAL_SLUG_PATTERN.test(name)) throw new Error('portal: 后须为有效的门户标识')
    if (params.size > 0) {
      const firstKey = params.keys().next().value
      throw new Error(`不支持的参数：${firstKey}`)
    }
    const id = POSITIVE_INT_PATTERN.test(name) ? Number(name) : undefined
    return {
      kind: 'portal',
      portalId: name,
      ...(id !== undefined ? { id } : {}),
    }
  }

  if (scheme === 'report') {
    if (!POSITIVE_INT_PATTERN.test(name)) throw new Error('report: 后须为正整数报表 ID')
    let boundTemplate = false
    for (const [k, v] of params.entries()) {
      if (k === 'template' && (v === '1' || v === '0')) {
        boundTemplate = v === '1'
      } else {
        throw new Error(`不支持的参数：${k}`)
      }
    }
    return {
      kind: 'report',
      reportId: Number(name),
      boundTemplate,
    }
  }

  if (scheme === 'record') {
    const table = name.toLowerCase()
    if (!IDENT_PATTERN.test(table)) throw new Error('record: 后须为有效的表单名')
    const rawId = params.get('id')
    if (!rawId || !RECORD_ID_PATTERN.test(rawId)) {
      throw new Error('record: 必须提供有效的 id 参数')
    }
    const id = POSITIVE_INT_PATTERN.test(rawId) ? Number(rawId) : rawId
    const tab = params.get('tab')
    if (params.has('tab') && !tab) throw new Error('record: tab 参数不能为空')
    for (const k of params.keys()) {
      if (k !== 'id' && k !== 'tab') throw new Error(`不支持的参数：${k}`)
    }
    return {
      kind: 'record',
      table,
      id,
      ...(tab ? { tab } : {}),
    }
  }

  if (scheme === 'new') {
    const table = name.toLowerCase()
    if (!IDENT_PATTERN.test(table)) throw new Error('new: 后须为有效的表单名')
    const defaults: Record<string, unknown> = {}
    let onClose: string | undefined

    for (const [k, v] of params.entries()) {
      if (k === 'onClose') {
        if (!v) throw new Error('new: onClose 参数不能为空')
        onClose = v
      } else if (k.startsWith('default.')) {
        const col = k.slice('default.'.length)
        if (!col || !/^[a-zA-Z_][a-zA-Z0-9_]*$/.test(col) || UNSAFE_KEYS.has(col)) {
          throw new Error(`无效的默认字段参数：${k}`)
        }
        defaults[col] = parseScalarValue(v)
      } else {
        throw new Error(`不支持的参数：${k}`)
      }
    }

    return {
      kind: 'new',
      table,
      defaults,
      ...(onClose ? { onClose } : {}),
    }
  }

  // Custom page protocol: <ns>:<name>[?k=v&...]
  if (!PAGE_PART_PATTERN.test(name) || scheme.length + 1 + name.length > 128) {
    throw new Error('页面标识须为 命名空间:名称')
  }
  const pageKey = `${scheme}:${name}`
  const props: Record<string, unknown> = {}
  for (const [k, v] of params.entries()) {
    if (!PROP_NAME_PATTERN.test(k) || /^on/i.test(k) || RESERVED_PROPS.has(k) || k.includes('.')) {
      throw new Error(`页面参数名无效：${k}`)
    }
    props[k] = parseScalarValue(v)
  }
  if (pageKey === 'page:managed') {
    const targetTable = typeof props.table === 'string' ? props.table.toLowerCase() : ''
    if (!IDENT_PATTERN.test(targetTable)) {
      throw new Error('受管页面需要目标表单参数 table')
    }
  }

  return {
    kind: 'page',
    pageKey,
    namespace: scheme,
    name,
    props,
    normalizedFromCustom,
  }
}

/** Safe wrapper around `parseNavUrl` returning `{ ok, target | error }`. */
export function tryParseNavUrl(
  raw: string,
  context?: PlaceholderContext,
): { ok: true; target: ParsedNavTarget } | { ok: false; error: string } {
  try {
    return { ok: true, target: parseNavUrl(raw, context) }
  } catch (e) {
    return { ok: false, error: (e as Error).message }
  }
}

/** Convert a parsed navigation target into legacy `NavigationTarget` used by `ManagedNavigationPage`. */
export function toNavigationTarget(target: ParsedNavTarget): NavigationTarget | undefined {
  switch (target.kind) {
    case 'table':
      return {
        table: target.table,
        ...(target.layoutId !== undefined ? { layout: target.layoutId } : {}),
      }
    case 'portal':
      return {
        table: '',
        portal: target.portalId,
      }
    case 'report':
      return {
        kind: 'report',
        report_id: target.reportId,
        bound_template: target.boundTemplate,
        table: '',
      }
    case 'page':
      return {
        kind: 'page',
        page_key: target.pageKey,
        props: target.props,
        table: target.pageKey,
      }
    default:
      return undefined
  }
}

/** Convert a parsed navigation target into an HTML5 history route path under `/app/:appKey/...`. */
export function toRouteLocation(target: ParsedNavTarget, appKey = 'default'): string {
  const safeAppKey = encodeURIComponent(appKey || 'default')
  const base = `/app/${safeAppKey}`

  switch (target.kind) {
    case 'table': {
      const search = new URLSearchParams()
      if (target.layout !== undefined) search.set('layout', String(target.layout))
      if (target.filter) {
        for (const [k, v] of Object.entries(target.filter)) {
          search.set(`filter.${k}`, v)
        }
      }
      const qs = search.toString()
      return `${base}/table/${encodeURIComponent(target.table)}${qs ? `?${qs}` : ''}`
    }
    case 'portal':
      return `${base}/portal/${encodeURIComponent(target.portalId)}`
    case 'report': {
      const qs = target.boundTemplate ? '?template=1' : ''
      return `${base}/report/${target.reportId}${qs}`
    }
    case 'record': {
      const qs = target.tab ? `?tab=${encodeURIComponent(target.tab)}` : ''
      return `${base}/record/${encodeURIComponent(target.table)}/${encodeURIComponent(String(target.id))}${qs}`
    }
    case 'new': {
      const search = new URLSearchParams()
      for (const [k, v] of Object.entries(target.defaults)) {
        search.set(`default.${k}`, String(v))
      }
      if (target.onClose) search.set('onClose', target.onClose)
      const qs = search.toString()
      return `${base}/record/${encodeURIComponent(target.table)}/new${qs ? `?${qs}` : ''}`
    }
    case 'page': {
      const search = new URLSearchParams()
      for (const [k, v] of Object.entries(target.props)) {
        search.set(k, String(v))
      }
      const qs = search.toString()
      return `${base}/page/${encodeURIComponent(target.pageKey)}${qs ? `?${qs}` : ''}`
    }
  }
}
