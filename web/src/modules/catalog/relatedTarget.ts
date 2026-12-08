/** Effect 11 (url actions new:<table> / list:<table>?...): what the host page opens. */
export interface RelatedTarget {
  table: string
  /** 0: a new record whose parent is `parent`. */
  id?: number
  parent?: { table: string; id: number }
  filter?: Record<string, string>
}
