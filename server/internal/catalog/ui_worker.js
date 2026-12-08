// Served as a dedicated Worker with its own Content-Security-Policy.
'use strict';
(() => {
  if (typeof document !== 'undefined') throw new Error('需要 Web Worker')
  const send = self.postMessage.bind(self)
  const listen = self.addEventListener.bind(self)
  const AsyncFunction = (async () => {}).constructor
  const waiting = new Map()
  let sequence = 0
  let started = false

  // Retain only JS built-ins. Remove ambient platform APIs from the scope and
  // its prototypes, including ones introduced by newer browser versions.
  const allowed = new Set(('self globalThis undefined Infinity NaN Object Array String Boolean Number BigInt ' +
    'Symbol Date Math JSON RegExp Map Set WeakMap WeakSet Promise Reflect Error TypeError RangeError ' +
    'ReferenceError SyntaxError URIError AggregateError ArrayBuffer DataView Int8Array Uint8Array ' +
    'Uint8ClampedArray Int16Array Uint16Array Int32Array Uint32Array Float32Array Float64Array ' +
    'BigInt64Array BigUint64Array Intl parseInt parseFloat isNaN isFinite encodeURI encodeURIComponent ' +
    'decodeURI decodeURIComponent').split(' '))
  function lockDown() {
    for (let target = self; target && target !== Object.prototype; target = Object.getPrototypeOf(target)) {
      for (const name of Reflect.ownKeys(target)) {
        if (allowed.has(name)) continue
        if (!Reflect.deleteProperty(target, name)) {
          const own = Object.getOwnPropertyDescriptor(target, name)
          if (own && !own.configurable && 'value' in own && !own.writable &&
              ['undefined', 'number', 'boolean', 'string', 'bigint'].includes(typeof own.value)) {
            // A frozen constant is not a capability. Chromium's WorkerGlobalScope exposes
            // TEMPORARY = 0 and PERSISTENT = 1 as read-only, non-configurable own properties;
            // redefining them throws and used to fail every script before it started.
            continue
          }
          // Fail closed if a browser exposes an irremovable capability.
          if (target[name] !== undefined) Object.defineProperty(target, name, { value: undefined })
        }
      }
    }
    for (const fn of [function () {}, async function () {}, function* () {}, async function* () {}]) {
      Object.defineProperty(Object.getPrototypeOf(fn), 'constructor', { value: undefined, configurable: false, writable: false })
    }
  }
  function freeze(value) {
    if (value && typeof value === 'object') {
      Object.values(value).forEach(freeze)
      Object.freeze(value)
    }
    return value
  }
  function call(method, args) {
    const seq = ++sequence
    return new Promise((resolve, reject) => {
      waiting.set(seq, resolve)
      try { send({ type: 'call', seq, method, args }) }
      catch (error) { waiting.delete(seq); reject(error) }
    })
  }
  const ui = Object.freeze({
    effect: (key, args = {}) => call('effect', [key, args]),
    openObject: (table, id) => call('openObject', [table, id]),
    openList: (table, filter = {}) => call('openList', [table, filter]),
    confirm: text => call('confirm', [text]),
    message: text => call('message', [text]),
    refresh: () => call('refresh', []),
    close: () => call('close', []),
  })
  listen('message', async ({ data }) => {
    if (data.type === 'result') {
      const resolve = waiting.get(data.seq)
      waiting.delete(data.seq)
      resolve?.(data.value)
    } else if (data.type === 'run' && !started) {
      started = true
      try {
        const body = new AsyncFunction('ui', 'context', data.script)
        const context = freeze(data.context)
        lockDown()
        await body(ui, context)
        send({ type: 'done' })
      } catch (e) {
        send({ type: 'error', message: e instanceof SyntaxError ? '界面脚本语法错误：' + e.message : String(e?.message ?? e) })
      }
    }
  })
})()
