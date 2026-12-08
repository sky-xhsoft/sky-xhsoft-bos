function parse(value: string): XMLDocument {
  return new DOMParser().parseFromString(value, 'application/xml')
}
export function xmlError(value: unknown): string {
  const text = String(value ?? '')
  if (!text.trim()) return ''
  // DTDs are deliberately unsupported on both sides; no entity or external resource expansion.
  const masked = text.replace(/<!--[\s\S]*?-->|<!\[CDATA\[[\s\S]*?\]\]>/g, (token) =>
    token.replace(/[^\n]/g, ' '),
  )
  const doctype = masked.search(/<!DOCTYPE\b/i)
  if (doctype >= 0) {
    const before = text.slice(0, doctype).split('\n')
    return `不是有效的 XML：第${before.length}行第${before.at(-1)!.length + 1}列，不支持DTD或实体声明`
  }
  const error = parse(text).getElementsByTagNameNS(
    'http://www.mozilla.org/newlayout/xml/parsererror.xml',
    'parsererror',
  )[0]
  if (!error) return ''
  const message = error.textContent ?? ''
  const match = message.match(/(?:line\s+(\d+).*?column\s+(\d+)|(\d+):(\d+):)/i)
  return `不是有效的 XML：第${match?.[1] ?? match?.[3] ?? 1}行第${match?.[2] ?? match?.[4] ?? 1}列，${message}`
}
export function xmlText(value: unknown): string {
  const text = String(value ?? '')
  if (!text.trim() || xmlError(text)) return text
  const doc = parse(text)
  const serializer = new XMLSerializer()
  function format(node: Node, depth: number): string {
    if (!(node instanceof Element)) return serializer.serializeToString(node)
    const children = Array.from(node.childNodes)
    // Mixed content, CDATA and xml:space carry meaningful whitespace: preserve whole subtree.
    if (
      node.getAttribute('xml:space') === 'preserve' ||
      children.some(
        (n) =>
          n.nodeType === Node.CDATA_SECTION_NODE ||
          (n.nodeType === Node.TEXT_NODE && !!n.textContent?.trim()),
      )
    )
      return serializer.serializeToString(node)
    const meaningful = children.filter((n) => n.nodeType !== Node.TEXT_NODE)
    if (!meaningful.length) return serializer.serializeToString(node)
    const shell = node.cloneNode(false) as Element
    const serialized = serializer.serializeToString(shell)
    const start = serialized.replace(/\s*\/>$/, '>')
    return `${start}\n${meaningful.map((n) => '  '.repeat(depth + 1) + format(n, depth + 1)).join('\n')}\n${'  '.repeat(depth)}</${node.tagName}>`
  }
  const declaration = text.match(/^\s*(<\?xml\s[^?]*\?>)/)?.[1]
  return [
    declaration,
    ...Array.from(doc.childNodes)
      .filter((n) => n.nodeType !== Node.TEXT_NODE)
      .map((n) => format(n, 0)),
  ]
    .filter(Boolean)
    .join('\n')
}
export function xmlSummary(value: unknown): string {
  // Display only: never use this whitespace-collapsed string for saving/formatting XML.
  return String(value ?? '')
    .replace(/\s+/g, ' ')
    .trim()
}
function escape(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}
export function highlightXML(value: string): string {
  const tokens =
    value.match(
      /<!--[\s\S]*?(?:-->|$)|<!\[CDATA\[[\s\S]*?(?:\]\]>|$)|<[^>"']*(?:(?:"[^"]*"|'[^']*')[^>"']*)*>|[^<]+|</g,
    ) ?? []
  return tokens
    .map((token) => {
      if (!/^<\/?[\w:.-]+/.test(token)) return escape(token)
      const parts = token.match(/^<\/?[\w:.-]+|\s+[\w:.-]+(?=\s*=)|"[^"]*"|'[^']*'|[\s\S]/g) ?? []
      return parts
        .map((part, i) => {
          const cls =
            i === 0 || /^\/?[>]$/.test(part)
              ? 'xml-tag'
              : /^\s+[\w:.-]+$/.test(part)
                ? 'xml-attr'
                : /^["']/.test(part)
                  ? 'xml-value'
                  : ''
          return cls ? `<span class="${cls}">${escape(part)}</span>` : escape(part)
        })
        .join('')
    })
    .join('')
}
