import DOMPurify from 'dompurify'

const filePath = /^\/api\/files\/[0-9a-f]{32}$/
export function richtextURL(value: string, image = false): boolean {
  if (filePath.test(value)) return true
  if (/[\\\s]/.test(value)) return false
  try {
    const url = new URL(value)
    if (url.username || url.password) return false
    if (!image && url.protocol === 'mailto:') return !!url.pathname && !/[<>]/.test(url.pathname)
    return ['http:', 'https:'].includes(url.protocol) && !!url.hostname
  } catch {
    return false
  }
}
const tags = [
  'p',
  'br',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'strong',
  'b',
  'em',
  'i',
  'u',
  's',
  'del',
  'span',
  'ul',
  'ol',
  'li',
  'blockquote',
  'a',
  'img',
  'table',
  'thead',
  'tbody',
  'tr',
  'th',
  'td',
  'pre',
  'code',
  'hr',
]
export function sanitizeRichtext(value: unknown): string {
  const fragment = DOMPurify.sanitize(String(value ?? ''), {
    ALLOWED_TAGS: tags,
    ALLOWED_ATTR: ['href', 'src', 'alt', 'title', 'colspan', 'rowspan', 'style'],
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
    RETURN_DOM_FRAGMENT: true,
  })
  fragment.querySelectorAll('*').forEach((node) => {
    for (const attr of Array.from(node.attributes)) {
      const tag = node.localName
      const allowed =
        (attr.name === 'href' && tag === 'a' && richtextURL(attr.value)) ||
        (attr.name === 'src' && tag === 'img' && richtextURL(attr.value, true)) ||
        (['alt', 'title'].includes(attr.name) && ['img', 'a'].includes(tag)) ||
        (['colspan', 'rowspan'].includes(attr.name) &&
          ['td', 'th'].includes(tag) &&
          /^[1-9][0-9]{0,2}$/.test(attr.value))
      if (attr.name === 'style') {
        const safe = attr.value
          .split(';')
          .flatMap((entry) => {
            const [property, raw = '', ...rest] = entry.split(':')
            const key = property!.trim().toLowerCase()
            const val = raw.trim().toLowerCase()
            if (rest.length) return []
            if (
              (['color', 'background-color'].includes(key) &&
                /^(#[0-9a-f]{3,8}|[a-z]{1,20}|rgba?\([0-9.,% ]+\))$/.test(val)) ||
              (key === 'text-align' && /^(left|right|center|justify)$/.test(val)) ||
              (key === 'text-decoration' && /^(underline|line-through)$/.test(val))
            )
              return [`${key}: ${val}`]
            return []
          })
          .join('; ')
        node.removeAttribute('style')
        if (safe) node.setAttribute('style', safe)
      } else if (!allowed) node.removeAttribute(attr.name)
    }
    if (node.localName === 'a' && node.hasAttribute('href')) node.setAttribute('rel', 'nofollow')
  })
  if (!(fragment.textContent ?? '').trim() && !fragment.querySelector('img[src]')) return ''
  const container = document.createElement('div')
  container.append(fragment)
  return container.innerHTML
}
