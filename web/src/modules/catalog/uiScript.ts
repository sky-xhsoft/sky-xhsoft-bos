/**
 * Managed UI actions (actiontype=ui): the action's JS script runs in a Web Worker
 * sandbox. The worker has no DOM, its network and messaging globals are removed
 * (fetch, XMLHttpRequest, importScripts, WebSocket, ...), and code can no longer be
 * compiled from strings once the script is loaded. The script reaches the page only
 * through the ui API, each call a postMessage the host answers:
 *
 *   ui.effect(key, args)      opens a registered UI effect (RegisteredActionEffect)
 *   ui.openObject(table, id)  ui.openList(table, filter)
 *   ui.confirm(text) -> bool  ui.message(text)  ui.refresh()  ui.close()
 *
 * `context` (table, id, ids, rows, record) is a frozen copy. The script's running time is limited (waits for the
 * page, such as a confirmation, are not counted, up to an overall limit); the host terminates the worker at its deadline.
 */

export interface UIScriptContext {
  table: string
  id?: number
  ids: number[]
  rows?: Record<string, unknown>[]
  record?: Record<string, unknown>
}

export interface UIScriptHost {
  effect(key: string, args: Record<string, string>): unknown
  openObject(table: string, id: number): unknown
  openList(table: string, filter: Record<string, string>): unknown
  confirm(text: string): Promise<boolean> | boolean
  message(text: string): unknown
  refresh(): unknown
  close(): unknown
}

/** The part of a Worker the runner uses; tests supply a Node worker with the same shape. */
export interface SandboxWorker {
  postMessage(message: unknown): void
  onmessage: ((event: { data: unknown }) => void) | null
  onerror: ((event: { message?: string; preventDefault?: () => void }) => void) | null
  terminate(): void
}

export interface UIScriptOptions {
  /** Running-time limit of the script; time spent waiting for the page (a confirmation) is not counted. */
  timeout?: number
  /** Overall limit, including waits for the page. */
  limit?: number
  signal?: AbortSignal
  createWorker?: () => SandboxWorker
}

export const UI_SCRIPT_TIMEOUT = 5000
export const UI_SCRIPT_LIMIT = 10 * 60 * 1000
export const UI_SCRIPT_TEXT = 500

/** Effects RegisteredActionEffect implements (server registry: managedaction/ui.go). */
export const registeredUIEffects = new Set([
  'identity.password',
  'identity.permissions',
  'jobs.trigger.check',
  'jobs.trigger.preview',
  'jobs.queue.control',
  'jobs.queue.status',
  'jobs.instance.create',
  'jobs.instance.run',
  'jobs.instance.history',
  'notice.submit',
  'notice.unsubmit',
  'message.void',
  'param.effective',
  'report.assign',
  'report.define',
  'report.recognize',
  'report.plan',
  'report.copy',
])

/**
 * ui.effect may open only a registered effect, and only the one the server
 * authorized for this execution (the action's declared effect).
 */
export function checkUIEffect(key: string, authorized: readonly string[]) {
  if (!registeredUIEffects.has(key)) throw new Error(`未登记的界面效果：${key}`)
  if (!authorized.includes(key)) throw new Error(`界面效果 ${key} 不是本动作登记的效果`)
}

function browserWorker(): SandboxWorker {
  return new Worker('/api/b/ui-worker.js') as unknown as SandboxWorker
}

function tableOf(value: unknown) {
  if (typeof value !== 'string' || !/^[a-z_][a-z0-9_]*$/.test(value))
    throw new Error('界面动作需要有效表名')
  return value
}

function textOf(value: unknown) {
  if (typeof value !== 'string') throw new Error('界面动作需要文本')
  return value.slice(0, UI_SCRIPT_TEXT)
}

function filterOf(value: unknown): Record<string, string> {
  const out: Record<string, string> = Object.create(null)
  if (value && typeof value === 'object' && Object.getPrototypeOf(value) === Object.prototype) {
    for (const [key, v] of Object.entries(value as Record<string, unknown>)) {
      if (v === null || ['string', 'number', 'boolean'].includes(typeof v))
        out[key] = String(v ?? '')
      else throw new Error('界面参数的值须为标量')
    }
  } else throw new Error('界面参数须为对象')
  return out
}

/** Runs one ui script; resolves when it finishes, rejects with its error, a timeout or a refused call. */
export function runUIScript(
  script: string,
  context: UIScriptContext,
  host: UIScriptHost,
  options: UIScriptOptions = {},
): Promise<void> {
  if (options.signal?.aborted) return Promise.reject(new Error('当前记录已变更'))
  const snapshot = JSON.parse(JSON.stringify(context))
  const worker = (options.createWorker ?? browserWorker)()
  return new Promise<void>((resolve, reject) => {
    let waiting = 0
    let done = false
    // The running-time budget pauses while the script waits for a host call.
    let budget = options.timeout ?? UI_SCRIPT_TIMEOUT
    let since = 0
    let timer: ReturnType<typeof setTimeout> | undefined
    const expire = () => finish(new Error('界面脚本执行超时'))
    const resume = () => {
      since = Date.now()
      timer = setTimeout(expire, budget)
    }
    const pause = () => {
      clearTimeout(timer)
      budget = Math.max(0, budget - (Date.now() - since))
    }
    const limit = setTimeout(expire, options.limit ?? UI_SCRIPT_LIMIT)
    let calls = 0
    const abort = () => finish(new Error('当前记录已变更'))
    let finished = false
    const finish = (error?: Error) => {
      if (finished) return
      finished = true
      clearTimeout(timer)
      clearTimeout(limit)
      worker.onmessage = null
      worker.onerror = null
      options.signal?.removeEventListener('abort', abort)
      worker.terminate()
      if (error) reject(error)
      else resolve()
    }
    const dispatch = async (method: string, args: unknown[]): Promise<unknown> => {
      switch (method) {
        case 'effect': {
          const key = textOf(args[0])
          const params = filterOf(args[1])
          for (const name of Object.keys(params)) {
            if (key !== 'jobs.trigger.preview' || !['cron', 'timezone'].includes(name)) {
              throw new Error(`界面效果 ${key} 不支持参数 ${name}`)
            }
          }
          return host.effect(key, params)
        }
        case 'openObject': {
          const id = Number(args[1])
          if (!args[0] || !Number.isSafeInteger(id) || id <= 0)
            throw new Error('ui.openObject 需要表名与记录 ID')
          return host.openObject(tableOf(args[0]), id)
        }
        case 'openList':
          if (!args[0]) throw new Error('ui.openList 需要表名')
          return host.openList(tableOf(args[0]), filterOf(args[1]))
        case 'confirm':
          return (await host.confirm(textOf(args[0]))) === true
        case 'message':
          return host.message(textOf(args[0]))
        case 'refresh':
          return host.refresh()
        case 'close':
          return host.close()
      }
      throw new Error(`界面脚本不支持 ui.${method}`)
    }
    worker.onerror = (event) => {
      event.preventDefault?.()
      finish(new Error(event.message || '界面脚本执行失败'))
    }
    worker.onmessage = (event) => {
      const data = (event.data ?? {}) as {
        type?: string
        seq?: number
        method?: string
        args?: unknown[]
        message?: string
      }
      if (data.type === 'done') {
        done = true
        if (!waiting) finish()
        return
      }
      if (data.type === 'error') return finish(new Error(data.message || '界面脚本执行失败'))
      if (data.type !== 'call' || typeof data.seq !== 'number') return
      const seq = data.seq
      if (++calls > 128) return finish(new Error('界面脚本调用次数超限'))
      if (!waiting++) pause()
      void dispatch(String(data.method), Array.isArray(data.args) ? data.args : []).then(
        (value) => {
          if (finished) return
          if (!--waiting && !done) resume()
          if (done && !waiting) return finish()
          // Only plain data goes back into the sandbox.
          worker.postMessage({
            type: 'result',
            seq,
            value: typeof value === 'boolean' ? value : null,
          })
        },
        (e: unknown) => {
          // A refused call ends the script: the action's UI is not what it declared.
          finish(e instanceof Error ? e : new Error(String(e)))
        },
      )
    }
    options.signal?.addEventListener('abort', abort, { once: true })
    resume()
    try {
      worker.postMessage({ type: 'run', script, context: snapshot })
    } catch (error) {
      finish(error instanceof Error ? error : new Error(String(error)))
    }
  })
}
