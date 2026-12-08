import type { Model } from '../../api'

type Sanitizer = (value: unknown) => string
let sanitizer: Sanitizer | undefined
let loading: Promise<Sanitizer> | undefined
export function loadRichtextSanitizer(): Promise<Sanitizer> {
  return (loading ??= import('./richtextSanitize').then((m) => (sanitizer = m.sanitizeRichtext)))
}
export function prepareRichtextValidation(model: Model) {
  if (model.fields.some((f) => f.display_type === 'richtext')) return loadRichtextSanitizer()
}
// Save callers await prepareRichtextValidation; without it validation fails closed on raw length.
export function richtextValidationValue(value: unknown): string {
  return sanitizer ? sanitizer(value) : String(value ?? '')
}

// DOMParser's detached document is inert. Never attach parsed user nodes to a live document.
// Lists only need plain text and do not download the editor or sanitizer.
export function richtextText(value: unknown): string {
  const doc = new DOMParser().parseFromString(String(value ?? ''), 'text/html')
  doc.querySelectorAll('script,style,iframe,object,template').forEach((node) => node.remove())
  doc.querySelectorAll('br,p,h1,h2,h3,h4,h5,h6,li,tr,blockquote,pre').forEach((node) => {
    node.append(doc.createTextNode(' '))
  })
  return (doc.body.textContent ?? '').replace(/\s+/g, ' ').trim()
}
export function richtextSummary(value: unknown): string {
  const text = richtextText(value)
  return [...text].length > 100 ? [...text].slice(0, 100).join('') + '…' : text
}
