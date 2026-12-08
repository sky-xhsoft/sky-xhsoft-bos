import { afterEach, expect, it, vi } from 'vitest'
import { setUser } from '../../api'
import { tableActions } from './actionCache'

afterEach(() => {
  setUser(null)
  vi.unstubAllGlobals()
})

it('shares table actions until the user or policy changes', async () => {
  const fetch = vi.fn(
    async () =>
      new Response(JSON.stringify([{ id: 1 }]), { headers: { 'X-XHSKY-Policy-Version': '10' } }),
  )
  vi.stubGlobal('fetch', fetch)
  const [a, b] = await Promise.all([tableActions<{ id: number }>('t'), tableActions('t')])
  expect(fetch).toHaveBeenCalledTimes(1)
  a[0]!.id = 9
  expect(b).toEqual([{ id: 1 }])
  await tableActions('t')
  expect(fetch).toHaveBeenCalledTimes(1)
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await tableActions('t')
  expect(fetch).toHaveBeenCalledTimes(2)
  setUser(null)
  await tableActions('t')
  expect(fetch).toHaveBeenCalledTimes(3)
  window.dispatchEvent(new Event('xhsky-policy-changed'))
  await tableActions('t')
  expect(fetch).toHaveBeenCalledTimes(4)
})
