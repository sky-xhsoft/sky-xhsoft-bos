import { beforeEach, expect, it, vi } from 'vitest'
import { api, type MenuItem, type Row } from '../../api'
import { getDefinition } from '../report/definition'
import { runReport } from '../report/runtime'
import { attainment, crmToday, day, periodRange, listRows } from './data'
import { effective, type PortalLayout } from './layout'
import { portalCards, recoveryDate } from './portal'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../report/definition', () => ({ getDefinition: vi.fn() }))
vi.mock('../report/runtime', () => ({ runReport: vi.fn() }))
beforeEach(() => vi.resetAllMocks())
const now = new Date(2026, 10, 25)
const signal = () => new AbortController().signal
const fixture = (table: string, label: string, module = 6): MenuItem => ({
  table,
  label,
  module,
  subsystem_id: module,
  subsystem: '客户关系',
  category: '销售',
  category_id: 30,
})
const menu = [
  // G8n report target; the other fixtures keep the legacy ba_report_<id> key.
  {
    ...fixture('managed:directory:300', '销售漏斗'),
    target: { kind: 'report' as const, report_id: 77, table: 'ba_report_77' },
  },
]
it('uses natural calendar periods including leap day and year boundaries', () => {
  expect(day(crmToday(new Date('2026-11-30T16:05:00Z')))).toBe('2026-12-01')
  expect(periodRange('last', new Date(2024, 2, 31))).toEqual({
    min: '2024-02-01',
    max: '2024-02-29',
  })
  expect(periodRange('last', new Date(2026, 0, 1))).toEqual({
    min: '2025-12-01',
    max: '2025-12-31',
  })
  expect(periodRange('quarter', now)).toEqual({ min: '2026-10-01', max: '2026-12-31' })
})
it('keeps personal ordering, visibility and width, then falls back to the first matching role', () => {
  const layout: PortalLayout = {
    manage_roles: true,
    personal: [{ key: 'rate', width: 12, visible: false }],
    roles: [
      {
        id: 1,
        name: '其他',
        member: false,
        components: [{ key: 'pipeline', visible: true, width: 5 }],
      },
      {
        id: 2,
        name: '销售',
        member: true,
        components: [{ key: 'deals', width: 5, visible: true }],
      },
    ],
  }
  expect(effective(layout)[0]).toEqual({ key: 'rate', width: 12, visible: false })
  expect(effective({ ...layout, personal: null })[0]).toEqual(layout.roles[1]!.components![0])
  expect(effective().filter((w) => w.visible)).toHaveLength(9)
})
it('pages through every result and keeps scope and order on subsequent pages', async () => {
  vi.mocked(api)
    .mockResolvedValueOnce({ rows: [{ id: 1 }], total: 2 })
    .mockResolvedValueOnce({ rows: [{ id: 2 }], total: 2 })
  expect(await listRows('crm_task', { assignee_id: 7 })).toEqual([{ id: 1 }, { id: 2 }])
  const q = new URL(String(vi.mocked(api).mock.calls[1]![0]), 'http://local').searchParams
  expect([q.get('page'), q.get('filter'), q.get('sort')]).toEqual(['2', '{"assignee_id":7}', 'id'])
})
it('reuses a published scoped funnel without double counting terminal or subtotal rows', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/data/crm_stage?'))
      return {
        rows: [
          {
            id: 20,
            name: '赢单',
            code: 'WON',
            sort_no: 20,
            probability: 100,
            terminal_flag: 'Y',
            won_flag: 'Y',
          },
          {
            id: 10,
            name: '接触',
            code: 'CONTACT',
            sort_no: 10,
            probability: 10,
            terminal_flag: 'N',
            won_flag: 'N',
          },
        ],
        total: 2,
      }
    throw Error(path)
  })
  vi.mocked(getDefinition).mockResolvedValue({
    source_table: 'crm_opportunity',
    revision: 9,
  } as Awaited<ReturnType<typeof getDefinition>>)
  vi.mocked(runReport).mockResolvedValue({
    name: '销售漏斗',
    revision: 9,
    source_rows: 4,
    columns: [
      { axis: 'V', key: 'd0', label: '阶段' },
      { axis: 'F', key: 'f0', label: '预计金额合计' },
      { axis: 'F', key: 'f1', label: '商机名称计数' },
    ],
    rows: [
      { d0: '10', g_d0: 0, f0: '250.00', f1: 3 },
      { d0: '20', g_d0: 0, f0: '90', f1: 1 },
      { d0: null, g_d0: 1, f0: '340', f1: 4 },
    ],
  })
  const card = portalCards(7, false, 'month', menu, signal(), now)
  const [pipeline, funnel] = await Promise.all([card('pipeline'), card('funnel')])
  expect(runReport).toHaveBeenCalledTimes(1)
  expect(runReport).toHaveBeenCalledWith(77, false, {
    revision: 9,
    parameters: {},
    filters: [{ field: 'CRM_OPPORTUNITY.ASSIGNEE_ID', op: 'in', values: ['7'] }],
  })
  expect(pipeline.value).toBe('¥ 250')
  expect(pipeline.detail).toBe('3 个商机')
  expect(funnel.lines?.map((l) => l.name)).toEqual(['接触', '赢单'])
  expect(funnel.lines?.[0]?.target?.filter).toEqual({ isactive: 'Y', assignee_id: 7, stage_id: 10 })
})
it('combines memberships and managed teams, uses the G4 amounts, and preserves empty denominator', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/data/crm_team_member?'))
      return { rows: [{ id: 3, team_id: 10 }], total: 1 }
    if (path.startsWith('/data/crm_team?')) return { rows: [{ id: 11 }], total: 1 }
    if (path.startsWith('/data/crm_contract?'))
      return {
        rows: [
          { id: 1, amount: 100, paid_amount: 100 },
          { id: 2, amount: 300, paid_amount: 0 },
        ],
        total: 2,
      }
    throw Error(path)
  })
  const rate = await portalCards(7, true, 'month', [], signal(), now)('rate')
  expect(rate.value).toBe('25.0%')
  expect(rate.target.filter).toMatchObject({
    team_id: { ids: [10, 11] },
    contract_state: ['ACTIVE', 'COMPLETE'],
  })
  vi.mocked(api).mockResolvedValue({ rows: [], total: 0 })
  expect((await portalCards(7, true, 'month', [], signal(), now)('rate')).value).toBe('—')
})
it('takes the earlier applicable recovery rule and excludes signed accounts', () => {
  const row: Row = {
    id: 1,
    assignee_id: 7,
    assigned_at: '2026-10-01',
    last_follow_at: '2026-11-01',
    first_deal_on: null,
  }
  const rule = { id: 1, idle_days: 30, no_deal_days: 60 }
  expect(recoveryDate(row, rule)).toBe('2026-11-30')
  expect(recoveryDate({ ...row, assigned_at: null, creationdate: '2026-10-01' }, rule)).toBe(
    '2026-11-30',
  )
  expect(recoveryDate({ ...row, first_deal_on: '2026-10-10' }, rule)).toBeUndefined()
})
it('restricts upcoming installments to active scoped contracts and positive outstanding amounts', async () => {
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.startsWith('/data/crm_contract?')) return { rows: [{ id: 5 }], total: 1 }
    if (path.startsWith('/data/crm_payment_plan?')) {
      expect(JSON.parse(new URL(path, 'http://local').searchParams.get('filter')!)).toEqual({
        isactive: 'Y',
        due_on: { min: '2026-11-25', max: '2026-12-02' },
      })
      return {
        rows: [
          { id: 2, contract_id: 5, planned_amount: 10, received_amount: 10 },
          { id: 3, contract_id: 6, planned_amount: 100, received_amount: 0 },
          {
            id: 4,
            contract_id: 5,
            planned_amount: 10,
            received_amount: 4,
            due_on: '2026-12-02',
            installment_no: 1,
          },
        ],
        total: 3,
      }
    }
    throw Error(path)
  })
  const view = await portalCards(7, false, 'month', [], signal(), now)('payments')
  expect(view.target.ids).toEqual([4])
  expect(view.lines?.[0]?.detail).toContain('¥ 6')
})
it('uses the signed date for deal value and compares customer creation across natural months', async () => {
  const reports = [
    { ...fixture('managed:directory:31', '客户分布'), target: { table: 'ba_report_31' } },
    { ...fixture('managed:directory:32', '成交分析'), target: { table: 'ba_report_32' } },
  ]
  vi.mocked(getDefinition).mockImplementation(
    async (id) =>
      ({ source_table: id === 31 ? 'crm_account' : 'crm_contract', revision: 1 }) as Awaited<
        ReturnType<typeof getDefinition>
      >,
  )
  vi.mocked(runReport).mockImplementation(async (id, _, input) => {
    const customers = id === 31
    const dates = input.filters.find((f) => f.op === 'between')!
    expect(dates.field).toBe(customers ? 'CRM_ACCOUNT.CREATIONDATE' : 'CRM_CONTRACT.SIGNED_ON')
    const value = customers ? (dates.values[0] === '2026-10-01' ? 10 : 15) : 120
    return {
      name: '统计',
      revision: 1,
      source_rows: value,
      columns: [{ axis: 'F', key: 'f2', label: customers ? '客户编号计数' : '合同金额合计' }],
      rows: [
        { g_d0: 0, f2: value },
        { g_d0: 1, f2: value },
      ],
    }
  })
  const card = portalCards(7, false, 'month', reports, signal(), now)
  const [customers, deals] = await Promise.all([card('customers'), card('deals')])
  expect(customers.value).toBe('15')
  expect(customers.detail).toBe('较上期 +50.0%')
  expect(deals.value).toBe('¥ 120')
  expect(deals.target.filter).toMatchObject({
    signed_on: { min: '2026-11-01', max: '2026-11-30' },
    contract_state: ['ACTIVE', 'COMPLETE'],
  })
})
it('computes deal target attainment and shows a dash for an empty or zero target', () => {
  expect(attainment(250000, '1000000')).toBe('25%')
  expect(attainment(1500000, 1000000)).toBe('150%')
  expect(attainment(0, '1000000')).toBe('0%')
  for (const target of [undefined, null, '', '0', 0, '-5', 'abc'])
    expect(attainment(100, target)).toBe('—')
})
it('reads the deal target for the deal card and falls back to the plain amount on failure', async () => {
  const reports = [
    { ...fixture('managed:directory:32', '成交分析'), target: { table: 'ba_report_32' } },
  ]
  vi.mocked(getDefinition).mockResolvedValue({
    source_table: 'crm_contract',
    revision: 1,
  } as Awaited<ReturnType<typeof getDefinition>>)
  vi.mocked(runReport).mockResolvedValue({
    name: '统计',
    revision: 1,
    source_rows: 1,
    columns: [{ axis: 'F', key: 'f2', label: '合同金额合计' }],
    rows: [{ g_d0: 0, f2: 250000 }],
  } as Awaited<ReturnType<typeof runReport>>)
  const read = (value: unknown) =>
    vi.mocked(api).mockImplementation(async (path) => {
      expect(path).toBe('/form-parameters/crm_contract/deal_target')
      return { code: 'deal_target', type: 'N', value } as never
    })
  read('1000000')
  let card = await portalCards(7, false, 'month', reports, signal(), now)('deals')
  expect(card.value).toBe('¥ 250,000')
  expect(card.detail).toBe('目标完成 25%')
  read('0')
  card = await portalCards(7, false, 'month', reports, signal(), now)('deals')
  expect(card.detail).toBe('目标完成 —')
  vi.mocked(api).mockRejectedValue(new Error('403'))
  card = await portalCards(7, false, 'month', reports, signal(), now)('deals')
  expect(card.value).toBe('¥ 250,000')
  expect(card.detail).toBeUndefined()
})
