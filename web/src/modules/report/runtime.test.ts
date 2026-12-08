import { describe, expect, it } from 'vitest'
import { formatValue, pivot } from './runtime'
describe('BA result rendering', () => {
  it('formats decimal strings without losing precision and keeps percentage scale', () => {
    expect(formatValue('9007199254740993.015', '#0.00')).toBe('9007199254740993.02')
    expect(formatValue('0.125', '0.00%')).toBe('12.50%')
    expect(formatValue('-12345.5', '###,###,##0.00')).toBe('-12,345.50')
    expect(formatValue(null, '#0')).toBe('—')
  })
  it('distinguishes null members, literal total labels and grouping totals', () => {
    const result = pivot({
      name: 'test',
      revision: 1,
      source_rows: 2,
      columns: [
        { key: 'd0', label: '区域', axis: 'V' },
        { key: 'd1', label: '月份', axis: 'H' },
        { key: 'f0', label: '金额', axis: 'F' },
      ],
      rows: [
        { d0: null, g_d0: 0, d1: '1月', g_d1: 0, f0: '2' },
        { d0: '合计', g_d0: 0, d1: '1月', g_d1: 0, f0: '3' },
        { d0: null, g_d0: 1, d1: null, g_d1: 1, f0: '5' },
      ],
    })
    expect(result.rows).toHaveLength(3)
    expect(result.columns).toHaveLength(2)
    expect(result.rows[0]?.labels).toEqual(['(空)'])
    expect(result.rows[2]?.labels).toEqual(['合计'])
  })
})
