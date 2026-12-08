// @vitest-environment node
import { readFileSync } from 'node:fs'
import { Worker } from 'node:worker_threads'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { checkUIEffect, runUIScript, type SandboxWorker, type UIScriptHost } from './uiScript'

// The sandbox source runs in a real thread. The shim gives it a worker's self,
// postMessage and message events; the sandbox must still remove Node's own
// network globals (fetch, WebSocket, BroadcastChannel, ...).
const shim = `
const { parentPort } = require('node:worker_threads');
globalThis.self = globalThis;
const listeners = [];
globalThis.postMessage = (message) => parentPort.postMessage(message);
globalThis.addEventListener = (type, listener) => { if (type === 'message') listeners.push(listener); };
parentPort.on('message', (data) => { for (const listener of listeners) listener({ data }); });
`
const workers: Worker[] = []
const source = readFileSync(
  new URL('../../../../server/internal/catalog/ui_worker.js', import.meta.url),
  'utf8',
)
function nodeWorker(prefix = ''): SandboxWorker {
  const thread = new Worker(shim + prefix + source, { eval: true })
  workers.push(thread)
  const sandbox: SandboxWorker = {
    onmessage: null,
    onerror: null,
    postMessage: (message) => thread.postMessage(message),
    terminate: () => void thread.terminate(),
  }
  thread.on('message', (data) => sandbox.onmessage?.({ data }))
  thread.on('error', (e) => sandbox.onerror?.({ message: String(e) }))
  return sandbox
}
afterEach(async () => {
  await Promise.all(workers.splice(0).map((w) => w.terminate()))
})

function host(overrides: Partial<UIScriptHost> = {}): UIScriptHost & { messages: string[] } {
  const messages: string[] = []
  return {
    messages,
    effect: vi.fn(),
    openObject: vi.fn(),
    openList: vi.fn(),
    confirm: vi.fn(() => true),
    message: (text: string) => void messages.push(text),
    refresh: vi.fn(),
    close: vi.fn(),
    ...overrides,
  }
}
const context = {
  table: 'sys_users',
  id: 7,
  ids: [7],
  rows: [{ id: 7 }],
  record: { name: '张三', tags: ['a'] },
}
const run = (script: string, h: UIScriptHost, timeout = 2000) =>
  runUIScript(script, context, h, { timeout, createWorker: nodeWorker })

describe('ui script sandbox', () => {
  it('relays the ui API and passes a frozen context', async () => {
    const h = host()
    await run(
      `
      ui.message(context.table + '/' + context.id + '/' + context.record.name)
      if (await ui.confirm('继续？')) await ui.effect('jobs.trigger.preview', { timezone: 'UTC' })
      await ui.openObject('sys_users', context.ids[0])
      await ui.openList('sys_message', { status: 'W', count: 2 })
      context.record.name = '改'
      context.rows[0].id = 8
      ui.message(String(context.rows[0].id))
      ui.message(Object.isFrozen(context.record.tags) + ':' + context.record.name)
      await ui.refresh(); await ui.close()
    `,
      h,
    )
    expect(h.messages).toEqual(['sys_users/7/张三', '7', 'true:张三'])
    expect(h.effect).toHaveBeenCalledWith('jobs.trigger.preview', { timezone: 'UTC' })
    expect(h.openObject).toHaveBeenCalledWith('sys_users', 7)
    expect(h.openList).toHaveBeenCalledWith('sys_message', { status: 'W', count: '2' })
    expect(h.refresh).toHaveBeenCalled()
    expect(h.close).toHaveBeenCalled()
  })

  it('removes network, messaging and code-from-string capabilities', async () => {
    const h = host()
    await run(
      `
      const names = ['fetch', 'XMLHttpRequest', 'importScripts', 'WebSocket', 'EventSource', 'BroadcastChannel',
        'Worker', 'indexedDB', 'postMessage', 'addEventListener', 'eval', 'Function', 'setTimeout']
      ui.message(names.filter((name) => typeof self[name] !== 'undefined' || typeof globalThis[name] !== 'undefined').join(','))
      const ctor = [function () {}, async function () {}].map((f) => typeof f.constructor)
      ui.message(ctor.join(','))
      let failed = ''
      try { await fetch('/api/x') } catch (e) { failed = e.constructor.name }
      ui.message(failed)
      ui.message(typeof document + ',' + typeof window)
    `,
      h,
    )
    expect(h.messages).toEqual(['', 'undefined,undefined', 'ReferenceError', 'undefined,undefined'])
  })

  it('terminates a busy worker, not counting waits for the page up to the overall limit', async () => {
    await expect(run('while (true) {}', host(), 200)).rejects.toThrow('超时')
    // A confirmation answered after the running-time budget does not time the script out.
    const slow = host({
      confirm: vi.fn(() => new Promise<boolean>((resolve) => setTimeout(() => resolve(true), 400))),
    })
    await run("if (await ui.confirm('等待')) ui.message('已确认')", slow, 200)
    expect(slow.messages).toEqual(['已确认'])
    // The budget resumes after the wait.
    await expect(run("await ui.confirm('等待'); while (true) {}", host(), 200)).rejects.toThrow(
      '超时',
    )
    // An unanswered call ends at the overall limit.
    const pending = host({ confirm: vi.fn(() => new Promise<boolean>(() => {})) })
    await expect(
      runUIScript("await ui.confirm('等待')", context, pending, {
        timeout: 100,
        limit: 300,
        createWorker: nodeWorker,
      }),
    ).rejects.toThrow('超时')
    expect(pending.confirm).toHaveBeenCalledOnce()
  })

  it('keeps running on the frozen platform constants of a browser WorkerGlobalScope', async () => {
    // Chromium exposes TEMPORARY = 0 / PERSISTENT = 1 on the worker scope as read-only,
    // non-configurable own properties (I4a). They cannot be deleted nor redefined.
    const chromium = `
Object.defineProperty(globalThis, 'TEMPORARY', { value: 0, writable: false, configurable: false });
Object.defineProperty(globalThis, 'PERSISTENT', { value: 1, writable: false, enumerable: false, configurable: false });
`
    const effect = vi.fn((k: string) => checkUIEffect(k, ['jobs.instance.create']))
    const h = host({ effect })
    await runUIScript(
      "ui.message(typeof TEMPORARY + ':' + typeof PERSISTENT); await ui.effect('jobs.instance.create')",
      context,
      h,
      { timeout: 2000, createWorker: () => nodeWorker(chromium) },
    )
    expect(h.messages).toEqual(['number:number'])
    expect(h.effect).toHaveBeenCalledWith('jobs.instance.create', {})
  })

  it('fails closed on an irremovable capability instead of leaving it to the script', async () => {
    const capability = `
Object.defineProperty(globalThis, 'fetch', { value: () => 'leak', writable: false, configurable: false });
`
    const h = host()
    await expect(
      runUIScript("ui.message(String(fetch('/api/x')))", context, h, {
        timeout: 2000,
        createWorker: () => nodeWorker(capability),
      }),
    ).rejects.toThrow()
    expect(h.messages).toEqual([])
  })

  it('reports script errors and syntax errors', async () => {
    await expect(run(`throw new Error('业务错误')`, host())).rejects.toThrow('业务错误')
    await expect(run(`ui.message(`, host())).rejects.toThrow('语法错误')
    await expect(run(`await ui.openObject('', 0)`, host())).rejects.toThrow('ui.openObject')
    await expect(run(`await ui.openList('t', { a: { b: 1 } })`, host())).rejects.toThrow('标量')
  })

  it('refuses unknown effects and effects other than the authorized one', async () => {
    const authorized = (key: string) => host({ effect: (k) => checkUIEffect(k, [key]) })
    await expect(run(`await ui.effect('x.unknown')`, authorized('x.unknown'))).rejects.toThrow(
      '未登记的界面效果',
    )
    await expect(
      run(`await ui.effect('identity.permissions')`, authorized('identity.password')),
    ).rejects.toThrow('不是本动作登记的效果')
    await run(`await ui.effect('identity.password')`, authorized('identity.password'))
  })
})
