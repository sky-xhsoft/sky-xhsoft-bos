export type ScrollKind = 'begin' | 'prev' | 'next' | 'end'

/**
 * Original 首页 / 上页 / 下页 / 末页 (pc.scrollPage): the start row after a button, or
 * undefined when the button does nothing. -1 asks the server for the last `size` rows.
 */
export function scrollStart(kind: ScrollKind, start: number, size: number, total: number) {
  if (kind === 'begin') return 0
  if (kind === 'prev') return Math.max(0, start - size)
  if (kind === 'next') return start + size >= total ? undefined : start + size
  return -1
}

/** Start row of the neighbouring page for 上一条 / 下一条 across a page boundary. */
export function adjacentStart(
  delta: number,
  start: number,
  size: number,
  shown: number,
  total: number,
) {
  if (delta < 0) return start <= 0 ? undefined : Math.max(0, start - size)
  return start + shown >= total ? undefined : start + size
}
