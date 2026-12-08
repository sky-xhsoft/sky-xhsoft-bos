import { afterEach, expect, it, vi } from 'vitest'
import { randomKey } from './randomKey'

afterEach(() => vi.unstubAllGlobals())
it('falls back to getRandomValues outside secure contexts', () => {
  // Plain HTTP: crypto exists without randomUUID.
  vi.stubGlobal('crypto', { getRandomValues: crypto.getRandomValues.bind(crypto) })
  const key = randomKey()
  expect(key).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  expect(randomKey()).not.toBe(key)
})
