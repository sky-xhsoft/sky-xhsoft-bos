export function safeImageURL(raw?: string): string {
  const value = raw?.trim() ?? ''
  if (
    value.includes('\\') ||
    [...value].some(
      (c) => c.charCodeAt(0) < 32 || (c.charCodeAt(0) >= 127 && c.charCodeAt(0) <= 159),
    )
  )
    return ''
  if (value.startsWith('/') && !value.startsWith('//')) return value
  if (!/^https?:\/\//i.test(value)) return ''
  try {
    const url = new URL(value)
    return url.hostname ? value : ''
  } catch {
    return ''
  }
}
