export function recordLocks(row: Record<string, unknown> | undefined): Record<string, string> {
  return (row?._state_locks ?? {}) as Record<string, string>
}
