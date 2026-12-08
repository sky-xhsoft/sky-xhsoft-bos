import { expect, it } from 'vitest'
import { dateTimeText, dateTimeWithOffset } from './dateTime'

it('displays the same instant in browser local time across API offsets', () => {
  // Vitest fixes TZ=Asia/Shanghai, independently of the host and database timezone.
  expect(new Date('2026-11-15T01:30:00Z').getTimezoneOffset()).toBe(-480)
  expect(dateTimeText('2026-11-15T09:30:00+08:00')).toBe('2026-11-15 09:30:00')
  expect(dateTimeText('2026-11-14T19:30:00-06:00')).toBe('2026-11-15 09:30:00')
  expect(dateTimeText('2026-11-15T06:34:56-06:00')).toBe('2026-11-15 20:34:56')
  expect(dateTimeText('2026-11-16T01:34:56+13:00', 'T')).toBe('2026-11-15T20:34:56')
  expect(dateTimeText('2026-11-15T18:34:56.123Z')).toBe('2026-11-16 02:34:56')
})

it('keeps legacy unzoned display values, empty values and invalid text stable', () => {
  expect(dateTimeText('2026-11-15 12:34:56')).toBe('2026-11-15 12:34:56')
  expect(dateTimeText(null)).toBe('')
  expect(dateTimeText('invalid')).toBe('invalid')
})

it('serializes local picker values with an explicit offset and round trips to local time', () => {
  for (const input of ['2026-11-15 09:30:00', '2026-11-15T09:30:00', '2026-11-15T09:30']) {
    const saved = dateTimeWithOffset(input)
    expect(saved).toBe('2026-11-15T09:30:00+08:00')
    expect(new Date(saved!).toISOString()).toBe('2026-11-15T01:30:00.000Z')
    expect(dateTimeText(saved)).toBe('2026-11-15 09:30:00')
  }
  expect(dateTimeWithOffset('2026-11-14T19:30:00-06:00')).toBe('2026-11-15T09:30:00+08:00')
  for (const empty of [null, undefined, '', 'invalid']) expect(dateTimeWithOffset(empty)).toBeNull()
})
