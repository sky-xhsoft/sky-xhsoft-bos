import { describe, expect, it } from 'vitest'
import { canonicalPath, summarizeRequests, type RequestSample } from '../../e2e/request-budget'

describe('browser request budget accounting', () => {
  it('normalizes parameter order but preserves pagination, parent and method distinctions', () => {
    expect(canonicalPath('/api/data/x?start=0&parent_id=2')).toBe(
      canonicalPath('/api/data/x?parent_id=2&start=0'),
    )
    const sample = (path: string, method = 'GET'): RequestSample => ({
      path,
      method,
      startMs: 0,
      endMs: 1,
      background: false,
      status: 200,
    })
    const result = summarizeRequests([
      sample('/api/data/x?start=0&parent_id=2'),
      sample('/api/data/x?parent_id=2&start=0'),
      sample('/api/data/x?parent_id=3&start=0'),
      sample('/api/data/x?parent_id=2&start=10'),
      sample('/api/data/x?parent_id=2&start=0', 'PATCH'),
    ])
    expect(result.total).toBe(5)
    expect(result.duplicateExtra).toBe(1)
  })

  it('counts errors and cancellations, reports polling separately and merges overlapping bands', () => {
    const sample = (startMs: number, endMs: number, path = '/api/meta/x'): RequestSample => ({
      path,
      method: 'GET',
      startMs,
      endMs,
      background: false,
    })
    const result = summarizeRequests([
      sample(0, 20),
      sample(5, 10),
      { ...sample(25, 30), failure: 'net::ERR_ABORTED' },
      { ...sample(35, 40), status: 403 },
      { ...sample(18, 45, '/api/me/notifications?limit=20'), background: true },
    ])
    expect(result).toMatchObject({ total: 5, foreground: 4, background: 1, duplicateExtra: 3 })
    expect(result.failures).toHaveLength(2)
    expect(result.bands.map((band) => band.requests.length)).toEqual([2, 1, 1])
    expect(result.apiSpanMs).toBe(40)
  })
})
