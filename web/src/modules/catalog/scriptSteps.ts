import { Modal } from '@arco-design/web-vue'

/**
 * Page steps of an SYS_ACTION script (server: b.ParseLegacyScript, effect code 9). The
 * original wrote js scripts into onclick; the new system receives parsed steps and runs
 * only these, never script text.
 */
export interface ScriptStep {
  kind: 'navigate' | 'open' | 'refresh' | 'reload' | 'message' | 'close'
  table?: string
  url?: string
  target?: string
  text?: string
}
export interface StepHooks {
  title: string
  refresh: () => void
  close: () => void
}
/** Same-site paths or http(s), as the server allows. */
function safeURL(raw = '') {
  const value = raw.trim()
  if (/^https?:\/\//i.test(value)) return value
  return value.startsWith('/') && !value.startsWith('//') ? value : ''
}
export function runScriptSteps(raw: string, hooks: StepHooks) {
  let steps: ScriptStep[]
  try {
    steps = JSON.parse(raw) as ScriptStep[]
  } catch {
    return
  }
  for (const step of steps) {
    switch (step.kind) {
      case 'navigate': // pc.navigate(table): open the table's list
        if (step.table)
          window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: step.table }))
        break
      case 'open': {
        // popup_window / showObject / art.dialog.open; _self would leave the one-page app.
        const url = safeURL(step.url)
        const target =
          step.target?.startsWith('_') && step.target !== '_self' ? step.target : '_blank'
        if (url) window.open(url, target, 'noopener')
        break
      }
      case 'refresh': // gc.refreshGrid()
        hooks.refresh()
        break
      case 'reload': // window.location.reload()
        window.location.reload()
        break
      case 'message': // alert / msgbox
        Modal.info({ title: hooks.title, content: step.text ?? '' })
        break
      case 'close': // window.close() → code 99
        hooks.close()
        break
    }
  }
}
