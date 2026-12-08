// SYS_DW_TOOLS has no open-mode field in the source schema. Use an explicit new-tab default.
export function toolLink(value: unknown): string {
  if (typeof value !== 'string' || !value.trim()) return ''
  const raw = value.trim()
  if ([...raw].some((c) => c.charCodeAt(0) <= 32 || c.charCodeAt(0) === 127 || c === '\\'))
    return ''
  if (!/^https?:\/\//i.test(raw) && !/^\/(?!\/)/.test(raw)) return ''
  try {
    const url = new URL(raw, 'https://xhsky.invalid')
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return ''
    // Block encoded control characters and backslashes as well as their literal forms.
    if (
      [...decodeURIComponent(raw)].some(
        (c) => c.charCodeAt(0) < 32 || c.charCodeAt(0) === 127 || c === '\\',
      )
    )
      return ''
    return raw
  } catch {
    return ''
  }
}

export function toolIcon(value: unknown): string {
  const link = toolLink(value)
  // Loading icons must not contact third parties or invoke application GET endpoints.
  return /^\/assets\//.test(link) && !decodeURIComponent(link).split('/').includes('..') ? link : ''
}
