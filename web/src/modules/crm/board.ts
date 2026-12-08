import { api, type Row } from '../../api'
import { label, numeric, type Stage } from './data'

export function stageColumns(stages: Stage[], rows: Row[], search: string) {
  const needle = search.trim().toLocaleLowerCase()
  const groups = new Map<number, Row[]>()
  for (const row of rows) {
    if (
      needle &&
      ![row.name, label(row, 'account_id')].some((v) =>
        String(v ?? '')
          .toLocaleLowerCase()
          .includes(needle),
      )
    )
      continue
    const stage = Number(row.stage_id)
    if (!groups.has(stage)) groups.set(stage, [])
    groups.get(stage)!.push(row)
  }
  const known = new Set(stages.map((s) => s.id))
  const columns = stages.map((stage) => ({ stage, rows: groups.get(stage.id) ?? [] }))
  const other = Array.from(groups.entries())
    .filter(([id]) => !known.has(id))
    .flatMap(([, items]) => items)
  if (other.length)
    columns.push({
      stage: {
        id: 0,
        name: '阶段不可用',
        code: '',
        probability: 0,
        sort_no: 0,
        terminal_flag: '',
        won_flag: '',
      },
      rows: other,
    })
  return columns.map((c) => ({
    ...c,
    amount: c.rows.every((r) => 'expected_amount' in r)
      ? c.rows.reduce((n, r) => n + numeric(r, 'expected_amount'), 0)
      : null,
  }))
}

export interface StateView {
  source: string
  version: string
  choices: { code: string; target: string; confirmation?: string }[]
}
export const statePath = (id: number) => `/data/crm_opportunity/${id}/transitions`
export async function moveOpportunity(row: Row, stage: Stage, view: StateView, confirmed: boolean) {
  if (view.source !== String(row.stage_id)) throw new Error('源阶段已变化，请刷新看板')
  const target = String(stage.id)
  const edge = view.choices.find((choice) => choice.target === target)
  // A missing choice also goes to G3 so its rejection is shown verbatim.
  await api(statePath(row.id), 'POST', {
    source: view.source,
    version: view.version,
    code: edge?.code ?? '',
    target,
    confirmed,
  })
}
