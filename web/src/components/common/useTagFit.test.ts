import { expect, it } from 'vitest'
import { fittingTags } from './useTagFit'
it('reserves a readable folding counter and adapts down to zero labels', () => {
  expect(fittingTags(200, [60, 60, 60], 28)).toBe(2)
  expect(fittingTags(110, [60, 60, 60], 28)).toBe(1)
  expect(fittingTags(75, [60, 60, 60], 28)).toBe(0)
  expect(fittingTags(70, [60], 28)).toBe(1)
  expect(fittingTags(200, [220], 28)).toBe(0)
})
