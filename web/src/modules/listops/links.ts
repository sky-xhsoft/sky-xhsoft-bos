export type ManagedLink =
  | { kind: 'object'; table: string; id: number }
  | { kind: 'table'; table: string }
  | { kind: 'external'; url: string }
  | { kind: 'unsupported' }
export function portalLink(
  raw: string,
  table: string,
  id?: number,
  tableParam = 'table',
  idParam = 'id',
): ManagedLink {
  if (!raw) return id ? { kind: 'object', table, id } : { kind: 'table', table }
  raw = raw.replaceAll('@ID@', String(id ?? ''))
  const command = /^javascript:pc\.navigate\(['"]([a-zA-Z_0-9]+)['"]\);?$/.exec(raw)
  if (command) return { kind: 'table', table: command[1]!.toLowerCase() }
  try {
    const url = new URL(raw, window.location.origin)
    if (!['http:', 'https:'].includes(url.protocol)) return { kind: 'unsupported' }
    if (url.pathname.endsWith('/object.jsp') || url.pathname === '/object') {
      const target = url.searchParams.get(tableParam) ?? table
      const record = Number(url.searchParams.get(idParam) ?? id)
      if (/^[a-zA-Z_0-9]+$/.test(target) && Number.isSafeInteger(record) && record > 0)
        return { kind: 'object', table: target.toLowerCase(), id: record }
    }
    if (/^https?:\/\//.test(raw)) return { kind: 'external', url: url.href }
  } catch {
    return { kind: 'unsupported' }
  }
  return { kind: 'unsupported' }
}
