import { expect, it } from 'vitest'
import { effectScope } from 'vue'
import { useLatestRequest } from './useLatestRequest'

it('aborts superseded work and work whose view scope is disposed', () => {
  const scope = effectScope()
  const reads = scope.run(useLatestRequest)!
  const old = reads.start()
  const current = reads.start()
  expect(old.aborted).toBe(true)
  expect(current.aborted).toBe(false)
  scope.stop()
  expect(current.aborted).toBe(true)
})
