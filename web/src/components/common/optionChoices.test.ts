import { afterEach, expect, it, vi } from 'vitest'
import { api, setUser } from '../../api'
import { optionChoices } from './optionChoices'
afterEach(() => {
  setUser(null)
  vi.unstubAllGlobals()
})
it('shares option reads with fields but preserves inactive history and invalidates on a publication', async () => {
  let version = '10'
  const fetch = vi.fn(
    async () =>
      new Response(
        JSON.stringify({
          rows: [
            { value: 'N', description: '旧', isactive: 'N', orderno: 1 },
            { value: 'Y', description: '新', isactive: 'Y', orderno: 2 },
          ],
        }),
        { headers: { 'X-XHSKY-Policy-Version': version } },
      ),
  )
  vi.stubGlobal('fetch', fetch)
  const choices = await optionChoices(238)
  choices[0]!.label = 'local edit'
  expect(await optionChoices(238)).toEqual([{ value: 'Y', label: '新' }])
  const history = await api<{ rows: unknown[] }>(
    '/data/sys_limitvalue?filter=%7B%22sys_limitvalue_group_id%22%3A238%7D&page_size=100',
  )
  expect(history.rows).toHaveLength(2)
  expect(fetch).toHaveBeenCalledTimes(1)
  version = '11'
  await api('/data/check')
  await optionChoices(238)
  expect(fetch).toHaveBeenCalledTimes(3)
  setUser(null)
  await optionChoices(238)
  expect(fetch).toHaveBeenCalledTimes(4)
})
