import { api, type MenuItem, type Row } from '../../api'
import { getDefinition, type Filter } from '../report/definition'
import { runReport } from '../report/runtime'
import { legacyReportID } from '../report/views'
import {
  attainment,
  day,
  daysAfter,
  crmToday,
  label,
  listRows,
  money,
  numeric,
  periodRange,
  stages,
  type Drill,
  type Filters,
  type Period,
} from './data'
import type { Widget } from './layout'

export interface Line {
  name: string
  detail: string
  id?: number
  target?: Drill
  amount?: number
}
export interface Card {
  value?: string
  detail?: string
  lines?: Line[]
  target: Drill
  report?: string
}
const active = { isactive: 'Y' }
const validContracts = { contract_state: ['ACTIVE', 'COMPLETE'] }
const dateText = (v: unknown) => String(v ?? '').slice(0, 10)
const sortDate = (rows: Row[], key: string) =>
  rows.sort((a, b) => String(a[key]).localeCompare(String(b[key])))
const sum = (rows: Record<string, unknown>[], key: string) =>
  rows.reduce((s, r) => s + numeric(r, key), 0)
export function recoveryDate(account: Row, rule: Row) {
  if (
    !('assigned_at' in account) ||
    !('first_deal_on' in account) ||
    !('last_follow_at' in account)
  )
    throw new Error('无权读取客户回收计时字段')
  if (!account.assignee_id || account.first_deal_on) return
  const assigned = dateText(account.assigned_at || account.creationdate)
  if (!assigned) throw new Error('缺少分配或创建日期')
  const followed = [assigned, dateText(account.last_follow_at)].sort().pop()!
  const local = (s: string) => new Date(s + 'T00:00:00')
  const idle = day(daysAfter(local(followed), numeric(rule, 'idle_days')))
  const unsold = day(daysAfter(local(assigned), numeric(rule, 'no_deal_days')))
  return idle <= unsold ? idle : unsold
}
async function teamIDs(actor: number, signal: AbortSignal) {
  const [members, managed] = await Promise.all([
    listRows('crm_team_member', { ...active, member_id: actor }, signal),
    listRows('crm_team', { ...active, manager_id: actor }, signal),
  ])
  return [...new Set([...members.map((r) => numeric(r, 'team_id')), ...managed.map((r) => r.id)])]
}
export function portalCards(
  actor: number,
  team: boolean,
  period: Period,
  menu: MenuItem[],
  signal: AbortSignal,
  now = crmToday(),
) {
  const range = periodRange(period, now)
  const today = day(now)
  const due = (n: number) => ({ min: today, max: day(daysAfter(now, n)) })
  let teams: ReturnType<typeof teamIDs> | undefined
  async function scope() {
    return team
      ? { key: 'team_id', ids: await (teams ??= teamIDs(actor, signal)) }
      : { key: 'assignee_id', ids: [actor] }
  }
  async function target(table: string, name: string, extra: Filters = {}): Promise<Drill> {
    const { key, ids } = await scope()
    return {
      table,
      label: name,
      filter: {
        ...active,
        ...(ids.length ? { [key]: ids.length === 1 ? ids[0] : { ids } } : { id: 0 }),
        ...extra,
      },
    }
  }
  const contracts = () => target('crm_contract', '有效合同', validContracts)
  const reports = new Map<string, ReturnType<typeof execute>>()
  async function execute(table: string, name: string, dates?: string, bounds = range) {
    // G8n report targets carry report_id; older publications only the ba_report_<id> key.
    const reportID = (m: MenuItem) =>
      m.target ? (m.target.report_id ?? legacyReportID(m.target.table)) : undefined
    const entry = menu.find((m) => m.subsystem === '客户关系' && m.label === name && reportID(m))
    if (!entry) throw new Error(name + '报表未配置或无访问权限')
    const id = reportID(entry)!
    const definition = await getDefinition(id, false, true)
    if (definition.source_table.toLowerCase() !== table) throw new Error(name + '报表来源已变更')
    const { key, ids } = await scope()
    const prefix = table.toUpperCase() + '.'
    const filters: Filter[] = [
      { field: prefix + key.toUpperCase(), op: 'in', values: (ids.length ? ids : [0]).map(String) },
    ]
    if (dates)
      filters.push({
        field: prefix + dates.toUpperCase(),
        op: 'between',
        values: [bounds.min, bounds.max],
      })
    signal.throwIfAborted()
    const result = await runReport(id, false, {
      revision: definition.revision,
      filters,
      parameters: {},
    })
    const rows = result.rows.filter(
      (r) => !Object.keys(r).some((k) => k.startsWith('g_') && Number(r[k]) !== 0),
    )
    function column(label: string, axis: string) {
      const matches = result.columns.filter((c) => c.axis === axis && c.label === label)
      if (matches.length !== 1) throw new Error(name + '报表缺少唯一可见的「' + label + '」列')
      return matches[0]!.key
    }
    return { rows, column, entry: entry.table }
  }
  function report(table: string, name: string, dates?: string) {
    if (!reports.has(name)) reports.set(name, execute(table, name, dates))
    return reports.get(name)!
  }
  let stageRead: ReturnType<typeof stages> | undefined
  async function card(key: Widget): Promise<Card> {
    if (key === 'customers') {
      const previous = periodRange(
        period === 'last' ? 'month' : period,
        daysAfter(new Date(range.min + 'T00:00:00'), -1),
      )
      const [view, before] = await Promise.all([
        report('crm_account', '客户分布', 'creationdate'),
        execute('crm_account', '客户分布', 'creationdate', previous)
          .then((v) => sum(v.rows, v.column('客户编号计数', 'F')))
          .catch(() => undefined),
      ])
      const count = sum(view.rows, view.column('客户编号计数', 'F'))
      const change = before ? (count / before - 1) * 100 : undefined
      return {
        value: String(count),
        detail:
          change === undefined
            ? before === 0
              ? '上期新增 0'
              : '上期对比不可用'
            : '较上期 ' + (change > 0 ? '+' : '') + change.toFixed(1) + '%',
        target: await target('crm_account', '新增客户', { creationdate: range }),
      }
    }
    if (key === 'deals') {
      const view = await report('crm_contract', '成交分析', 'signed_on')
      const total = sum(view.rows, view.column('合同金额合计', 'F'))
      // The target comes from the contract form's business-readable parameter; any failure keeps the plain amount.
      let detail: string | undefined
      try {
        const p = await api<{ value?: unknown }>(
          '/form-parameters/crm_contract/deal_target',
          'GET',
          undefined,
          { signal },
        )
        detail = '目标完成 ' + attainment(total, p.value)
      } catch {
        detail = undefined
      }
      return {
        value: money(total),
        detail,
        target: await target('crm_contract', '成交合同', { ...validContracts, signed_on: range }),
      }
    }
    if (key === 'pipeline' || key === 'funnel') {
      const [dict, view] = await Promise.all([
        (stageRead ??= stages(signal)),
        report('crm_opportunity', '销售漏斗'),
      ])
      const open = dict.filter((s) => s.terminal_flag === 'N')
      const drill = await target(
        'crm_opportunity',
        '进行中商机',
        open.length ? { stage_id: { ids: open.map((s) => s.id) } } : { id: 0 },
      )
      const stageKey = view.column('阶段', 'V')
      const amountKey = view.column('预计金额合计', 'F')
      const countKey = view.column('商机名称计数', 'F')
      const visibleStages =
        key === 'funnel' ? dict.filter((s) => s.terminal_flag === 'N' || s.won_flag === 'Y') : open
      const lines = visibleStages.map((s) => {
        const rows = view.rows.filter((r) => String(r[stageKey]) === String(s.id))
        const amount = sum(rows, amountKey),
          count = sum(rows, countKey)
        return {
          name: s.name,
          amount,
          count,
          detail: money(amount) + ' · ' + count + ' 个',
          target: { ...drill, label: s.name + '商机', filter: { ...drill.filter, stage_id: s.id } },
        }
      })
      return key === 'pipeline'
        ? {
            value: money(lines.reduce((n, l) => n + l.amount, 0)),
            detail: lines.reduce((n, l) => n + l.count, 0) + ' 个商机',
            target: drill,
          }
        : { lines, report: view.entry, target: drill }
    }
    if (key === 'tasks') {
      const filter = { ...active, assignee_id: actor, task_state: ['TODO', 'DOING'] }
      const rows = sortDate(await listRows('crm_task', filter, signal), 'due_at')
      return {
        target: { table: 'crm_task', label: '我的待办', filter },
        lines: rows.map((r) => ({
          id: r.id,
          name: label(r, 'subject'),
          detail:
            label(r, 'kind') +
            ' · ' +
            String(r.due_at ?? '—')
              .replace('T', ' ')
              .slice(0, 16),
        })),
      }
    }
    if (key === 'rate') {
      const drill = await contracts(),
        rows = await listRows(drill.table, drill.filter!, signal)
      const amount = sum(rows, 'amount'),
        paid = sum(rows, 'paid_amount')
      return {
        value: amount ? ((100 * paid) / amount).toFixed(1) + '%' : '—',
        detail: '待回款 ' + money(amount - paid),
        target: drill,
      }
    }
    if (key === 'contracts') {
      const drill = await target('crm_contract', '即将到期合同', {
        contract_state: 'ACTIVE',
        end_on: due(30),
      })
      const rows = sortDate(await listRows(drill.table, drill.filter!, signal), 'end_on')
      return {
        target: drill,
        lines: rows.map((r) => ({
          id: r.id,
          name: label(r, 'contract_no') + ' ' + label(r, 'name'),
          detail: dateText(r.end_on),
        })),
      }
    }
    if (key === 'payments') {
      const contract = await target('crm_contract', '执行中合同', { contract_state: 'ACTIVE' })
      const [parents, plans] = await Promise.all([
        listRows(contract.table, contract.filter!, signal),
        listRows('crm_payment_plan', { ...active, due_on: due(7) }, signal),
      ])
      const ids = new Set(parents.map((r) => r.id))
      const rows = sortDate(
        plans.filter(
          (r) =>
            ids.has(Number(r.contract_id)) &&
            numeric(r, 'planned_amount') > numeric(r, 'received_amount'),
        ),
        'due_on',
      )
      return {
        target: { table: 'crm_payment_plan', label: '即将到期回款', ids: rows.map((r) => r.id) },
        lines: rows.map((r) => ({
          id: r.id,
          name: label(r, 'contract_id') + ' 第 ' + r.installment_no + ' 期',
          detail:
            money(numeric(r, 'planned_amount') - numeric(r, 'received_amount')) +
            ' · ' +
            dateText(r.due_on),
        })),
      }
    }
    if (key === 'pool') {
      const drill = await target('crm_account', '公海即将回收', {
        first_deal_on: { input: 'IS NULL' },
      })
      const selected = await scope()
      const rules = await listRows('crm_pool_rule', active, signal)
      const byTeam = new Map<number, Row>()
      const candidatesByID = new Map<number, Row>()
      // The assignment timestamp is object-only. Limit object reads to customers whose
      // assignment, last contact or creation could reach a rule threshold this week.
      for (const rule of rules) {
        const teamID = numeric(rule, 'team_id')
        if (team && !selected.ids.includes(teamID)) continue
        byTeam.set(teamID, rule)
        const idle = numeric(rule, 'idle_days'),
          noDeal = numeric(rule, 'no_deal_days')
        const dates = (days: number) => ({
          min: day(daysAfter(now, -days)),
          max: day(daysAfter(now, 3 - days)),
        })
        const windows = [
          { last_follow_at: dates(idle) },
          { assigned_at: dates(idle) },
          { creationdate: dates(idle) },
          { assigned_at: dates(noDeal) },
          { creationdate: dates(noDeal) },
        ]
        const matches = await Promise.all(
          windows.map((window) =>
            listRows(drill.table, { ...drill.filter, team_id: teamID, ...window }, signal),
          ),
        )
        for (const row of matches.flat()) if (row.assignee_id) candidatesByID.set(row.id, row)
      }
      const candidates = [...candidatesByID.values()]
      const lines: Line[] = []
      for (let i = 0; i < candidates.length; i += 6) {
        const objects = await Promise.all(
          candidates
            .slice(i, i + 6)
            .map((a) => api<Row>('/data/crm_account/' + a.id, 'GET', undefined, { signal })),
        )
        for (const obj of objects) {
          const rule = byTeam.get(Number(obj.team_id))
          if (!rule || (!team && Number(obj.assignee_id) !== actor) || obj.isactive === 'N')
            continue
          const date = recoveryDate(obj, rule)
          if (date && date >= today && date <= due(3).max)
            lines.push({ id: obj.id, name: label(obj, 'name'), detail: date })
        }
      }
      lines.sort((a, b) => a.detail.localeCompare(b.detail))
      return { target: { ...drill, ids: lines.map((l) => l.id!) }, lines }
    }
    if (key === 'ranking') {
      const drill = await target('crm_contract', '成交排行', {
        ...validContracts,
        signed_on: range,
      })
      const rows = await listRows(drill.table, drill.filter!, signal)
      const groups = new Map<number, { name: string; amount: number }>()
      for (const row of rows) {
        const id = numeric(row, 'assignee_id')
        groups.set(id, {
          name: label(row, 'assignee_id'),
          amount: (groups.get(id)?.amount ?? 0) + numeric(row, 'amount'),
        })
      }
      return {
        target: drill,
        lines: [...groups]
          .sort((a, b) => b[1].amount - a[1].amount)
          .map(([id, g]) => ({
            name: g.name,
            detail: money(g.amount),
            target: { ...drill, filter: { ...drill.filter, assignee_id: id } },
          })),
      }
    }
    const drill = await target('crm_lead', '新增线索', {
      creationdate: { min: day(daysAfter(now, -29)), max: today },
    })
    const lines: Line[] = []
    for (let i = 0; i < 30; i += 5) {
      lines.push(
        ...(await Promise.all(
          Array.from({ length: 5 }, async (_, j) => {
            const date = day(daysAfter(now, -i - j))
            const filter = { ...drill.filter, creationdate: { min: date, max: date } }
            const query = new URLSearchParams({ filter: JSON.stringify(filter), page_size: '1' })
            const result = await api<{ total: number }>(
              '/data/crm_lead?' + query,
              'GET',
              undefined,
              { signal },
            )
            return {
              name: date,
              amount: result.total,
              detail: result.total + ' 条',
              target: { ...drill, filter },
            }
          }),
        )),
      )
    }
    return { lines, target: drill }
  }
  return card
}
