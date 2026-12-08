import { expect, it } from 'vitest'
import { referenceSelectionLabel } from './referenceSelection'
it('T09 preserves mixed include/exclude labels and legacy exclusion', () => {
  expect(
    referenceSelectionLabel({
      ids: [1],
      labels: ['甲'],
      excluded_ids: [2],
      excluded_labels: ['乙'],
    }),
  ).toBe('包含 甲；排除 乙')
  expect(referenceSelectionLabel({ ids: [2], exclude: true })).toBe('排除 2')
  expect(referenceSelectionLabel({ ids: [], excluded_ids: [3] })).toBe('排除 3')
  expect(referenceSelectionLabel(null)).toBe('')
})
