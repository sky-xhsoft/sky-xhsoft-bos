// Per-browser memory of how a list was left: the sort the user chose and the column widths they
// dragged to. Stored in localStorage under the list's table name; reads and writes never throw,
// so a blocked or full storage just means the list starts from its default layout.

export interface ListSortPreference {
  sort: string
  direction: string
}

export interface ListPreferences {
  sort?: ListSortPreference
  /** Column width in pixels by AG Grid column id. */
  widths?: Record<string, number>
}

const keyOf = (table: string) => `xhsky-list-prefs:${table}`

/** Keeps only the fields of the expected shape; anything else is ignored. */
function clean(value: unknown): ListPreferences | undefined {
  if (!value || typeof value !== 'object') return undefined
  const raw = value as Record<string, unknown>
  const out: ListPreferences = {}
  const sort = raw.sort as Record<string, unknown> | undefined
  if (sort && typeof sort.sort === 'string' && typeof sort.direction === 'string')
    out.sort = { sort: sort.sort, direction: sort.direction }
  const widths = raw.widths as Record<string, unknown> | undefined
  if (widths && typeof widths === 'object') {
    const kept = Object.entries(widths).filter(
      (entry): entry is [string, number] => typeof entry[1] === 'number' && entry[1] > 0,
    )
    if (kept.length) out.widths = Object.fromEntries(kept)
  }
  return out
}

export function readListPreferences(table: string): ListPreferences | undefined {
  try {
    const raw = localStorage.getItem(keyOf(table))
    return raw ? clean(JSON.parse(raw)) : undefined
  } catch {
    return undefined
  }
}

export function writeListPreferences(table: string, prefs: ListPreferences): void {
  try {
    localStorage.setItem(keyOf(table), JSON.stringify(clean(prefs) ?? {}))
  } catch {
    // Storage can be full or blocked (private window); the list then keeps its layout for this session.
  }
}
