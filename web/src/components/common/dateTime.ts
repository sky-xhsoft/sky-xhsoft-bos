const pad = (value: number) => String(value).padStart(2, '0')

function localText(timestamp: Date, separator: string) {
  const date = [timestamp.getFullYear(), pad(timestamp.getMonth() + 1), pad(timestamp.getDate())]
  const time = [timestamp.getHours(), timestamp.getMinutes(), timestamp.getSeconds()].map(pad)
  return `${date.join('-')}${separator}${time.join(':')}`
}

// DATETIME uses the browser's local timezone, regardless of the API/session output offset.
export function dateTimeText(value: unknown, separator = ' ') {
  const text = String(value ?? '')
  if (/(?:Z|[+-]\d{2}:\d{2})$/i.test(text)) {
    const timestamp = new Date(text)
    if (!Number.isNaN(timestamp.getTime())) return localText(timestamp, separator)
  }
  return text.replace('T', separator).replace(' ', separator).slice(0, 19)
}

// Pickers supply local wall time. Include the offset for that date (including DST), so
// the server stores the same instant and a subsequent local display does not shift.
export function dateTimeWithOffset(value: unknown) {
  if (value == null || value === '') return null
  const timestamp = new Date(String(value).replace(' ', 'T'))
  if (Number.isNaN(timestamp.getTime())) return null
  const offset = -timestamp.getTimezoneOffset()
  const hours = pad(Math.floor(Math.abs(offset) / 60))
  const minutes = pad(Math.abs(offset) % 60)
  return `${localText(timestamp, 'T')}${offset >= 0 ? '+' : '-'}${hours}:${minutes}`
}
