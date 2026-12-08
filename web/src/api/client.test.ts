import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api, setUser } from './client'
import type { User } from './types'

beforeEach(() => setUser(null))
afterEach(() => vi.unstubAllGlobals())

function respond(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

it('shares one request between identical concurrent GETs and gives each caller its own copy', async () => {
  const fetch = vi.fn(async () => respond({ rows: [1] }))
  vi.stubGlobal('fetch', fetch)
  const [a, b] = await Promise.all([
    api<{ rows: number[] }>('/meta/x'),
    api<{ rows: number[] }>('/meta/x'),
  ])
  expect(fetch).toHaveBeenCalledTimes(1)
  a.rows.push(2)
  expect(b.rows).toEqual([1])
  // Nothing is cached once the request settles.
  await api('/meta/x')
  expect(fetch).toHaveBeenCalledTimes(2)
})

it('never shares writes, requests with options, or different paths', async () => {
  const fetch = vi.fn(async () => respond({}))
  vi.stubGlobal('fetch', fetch)
  await Promise.all([api('/data/x', 'POST', { a: 1 }), api('/data/x', 'POST', { a: 1 })])
  await Promise.all([
    api('/meta/x', 'GET', undefined, { headers: { A: '1' } }),
    api('/meta/x'),
    api('/meta/y'),
  ])
  expect(fetch).toHaveBeenCalledTimes(5)
})

it('reports errors to every caller of a shared request', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => respond({ error: '无权限' }, 403)),
  )
  const results = await Promise.allSettled([api('/meta/z'), api('/meta/z')])
  expect(results.map((r) => r.status)).toEqual(['rejected', 'rejected'])
  expect((results[0] as PromiseRejectedResult).reason.message).toBe('无权限')
})

function versioned(body: unknown, version = '10', status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'X-XHSKY-Policy-Version': version },
  })
}
function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => {
    resolve = done
  })
  return { promise, resolve }
}
it('keeps pending data reads and cached metadata valid when statistical reports run', async () => {
  const list = deferred<Response>()
  const fetch = vi.fn(async (url: string) =>
    url.startsWith('/api/data/demo_account?') ? list.promise : versioned({}),
  )
  vi.stubGlobal('fetch', fetch)
  await api('/meta/demo_account')
  const query = '/data/demo_account?filter=active'
  const rows = api(query)
  const run = '/e/config/templates/123/run'
  await Promise.all([
    api(run, 'POST', { filters: [{ values: ['current'] }] }),
    api(run, 'POST', { filters: [{ values: ['previous'] }] }),
  ])
  list.resolve(versioned({ rows: [{ id: 1 }] }))
  await expect(rows).resolves.toEqual({ rows: [{ id: 1 }] })
  await api('/meta/demo_account')
  expect(fetch.mock.calls.map(([url]) => url)).toEqual([
    '/api/meta/demo_account',
    '/api' + query,
    '/api' + run,
    '/api' + run,
  ])
})
it('caches versioned metadata as independent copies, keeps data live and honors complete query keys', async () => {
  const fetch = vi.fn(async () => versioned({ fields: [{ mask: 'AMD' }] }))
  vi.stubGlobal('fetch', fetch)
  const a = await api<{ fields: { mask: string }[] }>('/meta/demo')
  a.fields[0]!.mask = ''
  expect(await api('/meta/demo')).toEqual({ fields: [{ mask: 'AMD' }] })
  await api('/references/1?limit=1&id=2&record=%7B%7D')
  await api('/references/1?record=%7B%7D&id=2&limit=1')
  await api('/references/1?limit=1&id=2&record=%7B%22parent%22%3A3%7D')
  await api('/data/demo?parent_id=1')
  await api('/data/demo?parent_id=1')
  expect(fetch).toHaveBeenCalledTimes(5)
})
it('invalidates every metadata category on publication and same-version draft/settings/favorite writes', async () => {
  let version = '10'
  const fetch = vi.fn(async () => versioned({}, version))
  vi.stubGlobal('fetch', fetch)
  const paths = [
    '/meta/demo',
    '/menu',
    '/b/navigation',
    '/favorites',
    '/c/me/options',
    '/b/capabilities',
    '/b/actions/demo?id=1',
    '/a/lists/demo/capabilities',
    '/data/sys_limitvalue?filter=%7B%22sys_limitvalue_group_id%22%3A238%7D&page_size=100',
    '/references/1?id=2&limit=1',
  ]
  const read = () => Promise.all(paths.map((path) => api(path)))
  await read()
  await read()
  expect(fetch).toHaveBeenCalledTimes(paths.length)
  version = '11'
  await api('/data/demo')
  await read()
  expect(fetch).toHaveBeenCalledTimes(paths.length * 2 + 1)
  await api('/data/sys_limitvalue/1', 'PATCH', { value: 'new draft' })
  await read()
  expect(fetch).toHaveBeenCalledTimes(paths.length * 3 + 2)
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await read()
  expect(fetch).toHaveBeenCalledTimes(paths.length * 4 + 2)
})
it('does not cache errors, missing version headers, active/historical option variants or searches together', async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(versioned({ error: 'denied' }, '10', 403))
    .mockImplementation(async () => versioned({}))
  vi.stubGlobal('fetch', fetch)
  await expect(api('/meta/demo')).rejects.toThrow('denied')
  await api('/meta/demo')
  await api('/data/sys_limitvalue?filter=all&page=1')
  await api('/data/sys_limitvalue?filter=active&page=1')
  await api('/data/sys_limitvalue?filter=all&page=2')
  await api('/references/1?q=a')
  await api('/references/1?q=a')
  expect(fetch).toHaveBeenCalledTimes(7)
})
it('reuses option dictionaries but keeps option maintenance sorting and refresh live', async () => {
  let response = 0
  const fetch = vi.fn(async () => versioned({ response: ++response }))
  vi.stubGlobal('fetch', fetch)
  const group = encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: 238 }))
  const active = encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: 238, isactive: 'Y' }))
  for (const path of [
    `/data/sys_limitvalue?filter=${group}&page_size=100`,
    `/data/sys_limitvalue?filter=${active}&page_size=100`,
    `/data/sys_limitvalue?filter=${group}&page_size=100&page=2`,
  ]) {
    const first = await api(path)
    expect(await api(path)).toEqual(first)
  }
  expect(fetch).toHaveBeenCalledTimes(3)
  const query = encodeURIComponent(JSON.stringify({ description: { input: 'T列表' } }))
  for (const path of [
    `/data/sys_limitvalue?filter=${query}&start=0&page_size=20&sort=value&direction=desc`,
    `/data/sys_limitvalue?filter=${group}&start=0&page_size=100`,
    '/data/sys_limitvalue?filter=%7B%7D&page_size=100',
    '/data/sys_limitvalue?filter=invalid&page_size=100',
    '/data/sys_limitvalue?filter=%7B%22sys_limitvalue_group_id%22%3A%7B%22input%22%3A%22238%22%7D%7D&page_size=100',
  ]) {
    const first = await api(path)
    expect(await api(path)).not.toEqual(first)
  }
  expect(fetch).toHaveBeenCalledTimes(13)
})
it('retries a late older policy response without rolling back the version or poisoning cached data', async () => {
  const old = deferred<Response>()
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(versioned({}, '10'))
    .mockReturnValueOnce(old.promise)
    .mockResolvedValueOnce(versioned({}, '11'))
    .mockImplementation(async () => versioned({ mask: 'Q' }, '11'))
  vi.stubGlobal('fetch', fetch)
  await api('/data/initial')
  const pending = api('/meta/demo')
  await api('/data/check')
  old.resolve(versioned({ mask: 'AMDQ' }, '10'))
  expect(await pending).toEqual({ mask: 'Q' })
  expect(await api('/meta/demo')).toEqual({ mask: 'Q' })
  expect(fetch).toHaveBeenCalledTimes(4)
})
it('retries pre-write replies even when a draft write does not advance the policy version', async () => {
  const old = deferred<Response>()
  vi.stubGlobal(
    'fetch',
    vi
      .fn()
      .mockReturnValueOnce(old.promise)
      .mockResolvedValueOnce(versioned({}))
      .mockImplementation(async () => versioned({ value: 'new' })),
  )
  const pending = api('/meta/demo')
  await api('/data/sys_column/1', 'PATCH', {})
  old.resolve(versioned({ value: 'old' }))
  expect(await pending).toEqual({ value: 'new' })
})
it('isolates sessions and rejects even noncooperative old-session fetches', async () => {
  const old = deferred<Response>()
  const fetch = vi
    .fn()
    .mockReturnValueOnce(old.promise)
    .mockImplementation(async () => versioned({ user: 'new' }))
  vi.stubGlobal('fetch', fetch)
  const pending = api('/meta/demo').catch((error: Error) => error.name)
  setUser(null)
  await expect(api('/meta/demo')).resolves.toEqual({ user: 'new' })
  old.resolve(versioned({ user: 'old' }, '99'))
  expect(await pending).toBe('AbortError')
  expect(await api('/meta/demo')).toEqual({ user: 'new' })
  expect(fetch).toHaveBeenCalledTimes(2)
})
it('cancels each subscriber independently and aborts transport only after the last subscriber leaves', async () => {
  const response = deferred<Response>()
  let transport!: AbortSignal
  const fetch = vi.fn((_path, options) => {
    transport = options.signal
    return response.promise
  })
  vi.stubGlobal('fetch', fetch)
  const a = new AbortController(),
    b = new AbortController()
  const first = api('/meta/demo', 'GET', undefined, { signal: a.signal }).catch(
    (error: Error) => error.name,
  )
  const second = api('/meta/demo', 'GET', undefined, { signal: b.signal })
  a.abort()
  expect(await first).toBe('AbortError')
  expect(transport.aborted).toBe(false)
  response.resolve(versioned({ ok: true }))
  expect(await second).toEqual({ ok: true })
  expect(fetch).toHaveBeenCalledTimes(1)
  const c = new AbortController()
  const abandoned = deferred<Response>()
  fetch.mockImplementation((_path, options) => {
    transport = options.signal
    return abandoned.promise
  })
  const third = api('/meta/other', 'GET', undefined, { signal: c.signal }).catch(
    (error: Error) => error.name,
  )
  c.abort()
  expect(await third).toBe('AbortError')
  expect(transport.aborted).toBe(true)
  fetch.mockImplementation(async () => versioned({ ok: true }))
  const retry = api('/meta/other')
  expect(fetch).toHaveBeenCalledTimes(3)
  abandoned.resolve(versioned({ ok: true }))
  await retry
})

it('keeps public module labels available when the initial session check expires', async () => {
  const modules = deferred<Response>()
  vi.stubGlobal(
    'fetch',
    vi
      .fn()
      .mockReturnValueOnce(modules.promise)
      .mockResolvedValueOnce(respond({ error: 'expired' }, 401)),
  )
  const pending = api('/login/modules')
  await expect(api('/me')).rejects.toThrow('expired')
  modules.resolve(respond({ modules: ['客户关系'] }))
  expect(await pending).toEqual({ modules: ['客户关系'] })
})

it('hands a shared read to a replacement component in the same render without restarting it', async () => {
  const response = deferred<Response>()
  const fetch = vi.fn(() => response.promise)
  vi.stubGlobal('fetch', fetch)
  const controller = new AbortController()
  const old = api('/meta/demo', 'GET', undefined, { signal: controller.signal }).catch(
    (error: Error) => error.name,
  )
  controller.abort()
  const next = api('/meta/demo')
  expect(await old).toBe('AbortError')
  response.resolve(versioned({ value: 'retained' }))
  expect(await next).toEqual({ value: 'retained' })
  expect(fetch).toHaveBeenCalledTimes(1)
})

it('restarts an abandoned business query immediately so timeout refresh cannot reuse a stuck request', async () => {
  const response = deferred<Response>()
  const fetch = vi
    .fn()
    .mockReturnValueOnce(response.promise)
    .mockImplementation(async () => versioned({ rows: [2] }))
  vi.stubGlobal('fetch', fetch)
  const controller = new AbortController()
  const old = api('/data/demo', 'GET', undefined, { signal: controller.signal }).catch(
    (error: Error) => error.name,
  )
  controller.abort()
  expect(await api('/data/demo')).toEqual({ rows: [2] })
  expect(fetch).toHaveBeenCalledTimes(2)
  expect(await old).toBe('AbortError')
  response.resolve(versioned({ rows: [1] }))
})

it('primes only the immutable screen model, keeps records live and invalidates both on writes', async () => {
  // A screen result must use the same revision/session rules as standalone metadata.
  const fetcher = vi.fn(
    async () =>
      new Response(JSON.stringify({ model: { name: 'example', mask: 'AMQ' }, record: { id: 1 } }), {
        headers: { 'X-XHSKY-Policy-Version': '800' },
      }),
  )
  vi.stubGlobal('fetch', fetcher)
  setUser({ id: 1, csrf: 'screen' } as User)
  const screen = await api<{ model: { mask: string } }>('/data/example/1?screen=1')
  screen.model.mask = ''
  expect((await api<{ mask: string }>('/meta/example')).mask).toBe('AMQ')
  expect(fetcher).toHaveBeenCalledTimes(1)
  await api('/data/example/1?screen=1')
  expect(fetcher).toHaveBeenCalledTimes(2)
  await api('/data/example/1', 'PATCH', { name: 'changed' })
  await api('/meta/example')
  expect(fetcher).toHaveBeenCalledTimes(4)
})

it('preserves the validation field when the configured message omits its label', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () =>
      respond(
        {
          error: '超过可用额度',
          fieldErrors: { amount: '超过可用额度' },
        },
        422,
      ),
    ),
  )
  await expect(api('/data/form', 'POST', { amount: 51 })).rejects.toMatchObject({
    status: 422,
    fieldErrors: { amount: '超过可用额度' },
  })
})
