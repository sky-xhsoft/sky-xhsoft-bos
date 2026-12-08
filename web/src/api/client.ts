import type { User } from './types'

export type RequestOptions = { headers?: Record<string, string>; signal?: AbortSignal }
export type ApiOptions = Record<string, string> | RequestOptions
let csrf = ''
let authenticated = false
let policyVersion = ''
let session = 0
let revision = 0
type Result = { ok: boolean; status: number; text: string; version: string; revision: number }
type Pending = { controller: AbortController; promise: Promise<Result>; users: number }
const inflight = new Map<string, Pending>()
const active = new Set<AbortController>()
const completed = new Map<string, Result>()

/** Whether an authenticated user session is currently active. */
export function hasSession() {
  return authenticated
}

/** The session's CSRF token, for requests that cannot use api() (e.g. uploads with progress). */
export function csrfToken() {
  return csrf
}
function invalidate() {
  revision++
  completed.clear()
  // Existing subscribers retry against the new revision when their old response arrives.
  inflight.clear()
}
window.addEventListener('xhsky-policy-changed', invalidate)
window.addEventListener('xhsky-favorites-changed', invalidate)
export function setUser(user: User | null) {
  authenticated = user !== null
  csrf = user?.csrf ?? ''
  policyVersion = ''
  session++
  for (const controller of active) controller.abort()
  invalidate()
  window.dispatchEvent(new Event('xhsky-user-changed'))
}
function abortError() {
  return new DOMException('请求已取消', 'AbortError')
}
function keyFor(path: string) {
  const url = new URL(path, 'http://xhsky.local')
  url.searchParams.sort()
  return url.pathname + (url.search ? url.search : '')
}
/** This table also has an ordinary maintenance list, whose reads must stay live. */
function optionDictionary(url: URL) {
  if (
    url.pathname !== '/data/sys_limitvalue' ||
    url.searchParams.get('page_size') !== '100' ||
    [...url.searchParams.keys()].some((key) => !['filter', 'page_size', 'page'].includes(key)) ||
    (url.searchParams.has('page') && !/^[1-9]\d*$/.test(url.searchParams.get('page')!))
  )
    return false
  try {
    const filter = JSON.parse(url.searchParams.get('filter') ?? 'null') as Record<
      string,
      unknown
    > | null
    return (
      !!filter &&
      Number.isSafeInteger(filter.sys_limitvalue_group_id) &&
      Number(filter.sys_limitvalue_group_id) > 0 &&
      Object.keys(filter).every((key) => ['sys_limitvalue_group_id', 'isactive'].includes(key)) &&
      (filter.isactive === undefined || filter.isactive === 'Y' || filter.isactive === 'N')
    )
  } catch {
    return false
  }
}
/** Only stable, authorized metadata/display reads. Business rows and searches stay live. */
function cacheable(path: string) {
  const url = new URL(path, 'http://xhsky.local')
  const name = url.pathname
  return (
    ['/menu', '/b/navigation', '/favorites', '/c/me/options', '/b/capabilities'].includes(name) ||
    /^\/meta\/[^/]+$/.test(name) ||
    /^\/b\/actions\/[^/]+$/.test(name) ||
    /^\/a\/lists\/[^/]+\/capabilities$/.test(name) ||
    /^\/bc\/print\/[^/]+\/templates$/.test(name) ||
    optionDictionary(url) ||
    (/^\/references\/[^/]+$/.test(name) &&
      !!url.searchParams.get('id') &&
      url.searchParams.get('limit') === '1')
  )
}
/** One caller leaving must not cancel a GET still used by another component. */
function subscribe(pending: Pending, key: string, signal?: AbortSignal): Promise<Result> {
  pending.users++
  return new Promise((resolve, reject) => {
    let done = false
    const release = () => {
      if (done) return false
      done = true
      signal?.removeEventListener('abort', cancel)
      if (--pending.users === 0) {
        // Vue can replace a field with another subscriber in the same render.
        // Cancel the caller now, and the transport once that handoff has finished.
        const cancelTransport = () => {
          if (pending.users !== 0) return
          if (inflight.get(key) === pending) inflight.delete(key)
          pending.controller.abort()
        }
        if (cacheable(key)) queueMicrotask(cancelTransport)
        else cancelTransport()
      }
      return true
    }
    const cancel = () => {
      if (release()) reject(abortError())
    }
    signal?.addEventListener('abort', cancel, { once: true })
    pending.promise.then(
      (result) => {
        if (release()) resolve(result)
      },
      (error: unknown) => {
        if (release()) reject(error)
      },
    )
    if (signal?.aborted) cancel()
  })
}
export async function api<T>(
  path: string,
  method = 'GET',
  body?: unknown,
  options: ApiOptions = {},
): Promise<T> {
  const wrapped = 'headers' in options || 'signal' in options
  const { headers, signal } = wrapped
    ? (options as RequestOptions)
    : { headers: options as Record<string, string>, signal: undefined }
  if (signal?.aborted) throw abortError()
  const owner = session
  const publicRead = path === '/login/modules' && method === 'GET'
  const share = method === 'GET' && body === undefined && !Object.keys(headers ?? {}).length
  const key = keyFor(path)
  let result: Result
  if (share) {
    const cached = completed.get(key)
    if (cached) return finish<T>(path, cached)
    let pending = inflight.get(key)
    if (!pending) {
      const controller = new AbortController()
      if (!publicRead) active.add(controller)
      pending = {
        controller,
        users: 0,
        promise: request(path, method, body, { signal: controller.signal }).finally(() =>
          active.delete(controller),
        ),
      }
      inflight.set(key, pending)
    }
    result = await subscribe(pending, key, signal)
  } else {
    result = await request(path, method, body, { headers, signal })
  }
  if ((!publicRead && owner !== session) || signal?.aborted) throw abortError()
  // A late response cannot restore an old permission snapshot or a pre-write draft.
  if (!publicRead && method === 'GET' && result.revision !== revision)
    return api<T>(path, method, body, options)
  const value = finish<T>(path, result)
  if (share && cacheable(path) && result.version && result.version === policyVersion) {
    if (completed.size >= 256) completed.delete(completed.keys().next().value!)
    completed.set(key, result)
  }
  // A screen's model is exactly GET /meta in the same authorized snapshot.
  // Prime only that immutable metadata entry, never the business rows/counts.
  const url = new URL(path, 'http://xhsky.local')
  if (
    share &&
    url.searchParams.get('screen') === '1' &&
    /^\/data\/[^/]+(?:\/\d+)?$/.test(url.pathname) &&
    result.version &&
    result.version === policyVersion
  ) {
    const model = (value as { model?: unknown }).model
    if (model) {
      if (completed.size >= 256) completed.delete(completed.keys().next().value!)
      completed.set(`/meta/${url.pathname.split('/')[2]}`, {
        ...result,
        text: JSON.stringify(model),
      })
    }
  }
  return value
}
async function request(path: string, method: string, body: unknown, options: RequestOptions) {
  const owner = session
  let started = revision
  const multipart = body instanceof FormData
  const response = await fetch('/api' + path, {
    method,
    signal: options.signal,
    credentials: 'same-origin',
    headers: {
      ...options.headers,
      ...(multipart ? {} : { 'Content-Type': 'application/json' }),
      'X-XHSKY-CSRF': csrf,
    },
    body: multipart ? body : body === undefined ? undefined : JSON.stringify(body),
  })
  if ((owner !== session && path !== '/login/modules') || options.signal?.aborted)
    throw abortError()
  // Running a published statistical report uses POST for its filters but only reads data.
  const reportRead = method === 'POST' && /^\/e\/config\/templates\/\d+\/run$/.test(path)
  if (response.ok && method !== 'GET' && !reportRead) {
    // Draft edits, favorites and user settings need invalidation even without a publication.
    invalidate()
    started = revision
  }
  if (response.ok && response.headers.get('X-XHSKY-Metadata-Draft') === 'true')
    window.dispatchEvent(new Event('xhsky-meta-draft-saved'))
  const version = response.headers.get('X-XHSKY-Policy-Version') ?? ''
  // CX-6 policy versions are monotonic bigint values; concurrent old responses may arrive late.
  const older =
    /^\d+$/.test(version) && /^\d+$/.test(policyVersion) && BigInt(version) < BigInt(policyVersion)
  if (version && !older && version !== policyVersion) {
    const changed = !!policyVersion
    policyVersion = version
    if (changed) {
      window.dispatchEvent(new Event('xhsky-policy-changed'))
      started = revision
    }
  }
  return {
    ok: response.ok,
    status: response.status,
    text: await response.text(),
    version,
    revision: older ? -1 : started,
  }
}
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly details?: unknown,
    readonly fieldErrors?: Record<string, string>,
  ) {
    super(message)
  }
}

function finish<T>(path: string, result: Result): T {
  const data = JSON.parse(result.text)
  if (!result.ok) {
    if (result.status === 401 && path !== '/login') {
      setUser(null)
      window.dispatchEvent(new Event('xhsky-session-expired'))
    }
    window.dispatchEvent(new Event('xhsky-api-error'))
    throw new ApiError(data.error || '请求失败', result.status, data.errors, data.fieldErrors)
  }
  return data as T
}
