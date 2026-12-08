import { api } from '../../api'

export interface OptionChoice {
  value: string
  label: string
}

/** Active option values of one option group, in display order (cached by the API per session/publication). */
export function optionChoices(group: number, signal?: AbortSignal): Promise<OptionChoice[]> {
  return api<{
    rows: { value: string; description?: string; isactive?: string; orderno?: number }[]
  }>(
    `/data/sys_limitvalue?filter=${encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: group }))}&page_size=100`,
    'GET',
    undefined,
    { signal },
  ).then((data) =>
    [...data.rows]
      .sort((a, b) => Number(a.orderno ?? 0) - Number(b.orderno ?? 0))
      .filter((r) => r.isactive !== 'N')
      .map((r) => ({ value: String(r.value), label: String(r.description ?? r.value) })),
  )
}
