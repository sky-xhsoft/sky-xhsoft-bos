import { createHash } from 'node:crypto'
import { performance } from 'node:perf_hooks'
import type { Page, Request, Response } from '../web/node_modules/@playwright/test'

export type RequestSample = {
  method: string
  path: string
  startMs: number
  endMs?: number
  durationMs?: number
  policyVersion?: string
  reportInputHash?: string
  status?: number
  failure?: string
  background: boolean
}

export function canonicalPath(raw: string) {
  const url = new URL(raw, 'http://budget.local')
  url.searchParams.sort()
  return url.pathname + url.search
}

export function summarizeRequests(requests: RequestSample[]) {
  const foreground = requests.filter((request) => !request.background)
  const counts = new Map<string, number>()
  for (const request of foreground) {
    const endpoint = `${request.method} ${canonicalPath(request.path)}`
    const key = request.reportInputHash ? `${endpoint} ${request.reportInputHash}` : endpoint
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  // Separate time bands only when every preceding request has finished. These
  // are observed API concurrency bands, not inferred dependency/causality edges.
  const bands: { startMs: number; endMs: number; requests: string[] }[] = []
  for (const request of [...foreground].sort((a, b) => a.startMs - b.startMs)) {
    const last = bands.at(-1)
    const end = request.endMs ?? request.startMs
    const label = `${request.method} ${request.path}`
    if (!last || request.startMs > last.endMs)
      bands.push({ startMs: request.startMs, endMs: end, requests: [label] })
    else {
      last.endMs = Math.max(last.endMs, end)
      last.requests.push(label)
    }
  }
  const duplicates = [...counts].filter(([, count]) => count > 1)
  return {
    total: requests.length,
    foreground: foreground.length,
    background: requests.length - foreground.length,
    duplicateExtra: duplicates.reduce((sum, [, count]) => sum + count - 1, 0),
    duplicates: Object.fromEntries(duplicates),
    failures: requests.filter((request) => request.failure || (request.status ?? 0) >= 400),
    bands,
    apiSpanMs: foreground.length
      ? Math.max(...foreground.map((r) => r.endMs ?? r.startMs)) -
        Math.min(...foreground.map((r) => r.startMs))
      : 0,
  }
}

export class RequestRecorder {
  private origin = performance.now()
  private samples = new Map<Request, RequestSample>()
  private pending = new Set<Request>()
  private changed = performance.now()

  constructor(private page: Page) {
    page.on('request', this.started)
    page.on('response', this.responded)
    page.on('requestfinished', this.finished)
    page.on('requestfailed', this.failed)
  }

  private started = (request: Request) => {
    const url = new URL(request.url())
    if (url.origin !== new URL(this.page.url()).origin || !url.pathname.startsWith('/api/')) return
    const method = request.method()
    // The CRM cards run the same published template for different date ranges.
    const reportInput =
      method === 'POST' && /^\/api\/e\/config\/templates\/\d+\/run$/.test(url.pathname)
        ? request.postData()
        : null
    this.changed = performance.now()
    this.pending.add(request)
    this.samples.set(request, {
      method,
      path: url.pathname + url.search,
      reportInputHash:
        reportInput === null ? undefined : createHash('sha256').update(reportInput).digest('hex'),
      startMs: this.changed - this.origin,
      background: url.pathname === '/api/me/notifications',
    })
  }

  private responded = (response: Response) => {
    const sample = this.samples.get(response.request())
    if (sample) {
      sample.status = response.status()
      sample.policyVersion = response.headers()['x-xhsky-policy-version']
    }
  }

  private complete(request: Request, failure?: string) {
    const sample = this.samples.get(request)
    if (!sample) return
    this.changed = performance.now()
    sample.endMs = this.changed - this.origin
    sample.durationMs = sample.endMs - sample.startMs
    if (failure) sample.failure = failure
    this.pending.delete(request)
  }

  private finished = (request: Request) => this.complete(request)
  private failed = (request: Request) =>
    this.complete(request, request.failure()?.errorText ?? 'requestfailed')

  async settle() {
    await this.page.waitForLoadState('networkidle')
    const deadline = performance.now() + 15000
    while (this.pending.size || performance.now() - this.changed < 750) {
      if (performance.now() > deadline) throw new Error('API requests did not settle in 15s')
      await new Promise((resolve) => setTimeout(resolve, 50))
    }
  }

  async measure(action: () => Promise<void>) {
    await this.settle()
    this.samples.clear()
    this.origin = performance.now()
    await action()
    await this.settle()
    const requests = [...this.samples.values()]
    return { elapsedMs: performance.now() - this.origin, requests, ...summarizeRequests(requests) }
  }

  dispose() {
    this.page.off('request', this.started)
    this.page.off('response', this.responded)
    this.page.off('requestfinished', this.finished)
    this.page.off('requestfailed', this.failed)
  }
}
