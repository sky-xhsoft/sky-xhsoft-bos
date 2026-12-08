import { createApp, defineComponent, h, nextTick } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../../api'
import OpportunityBoard from './OpportunityBoard.vue'

vi.mock('../../api', async (original) => ({
  ...(await original<typeof import('../../api')>()),
  api: vi.fn(),
}))
vi.mock('../../views/DataPage.vue', () => ({ default: { render: () => null } }))
vi.mock('./CrmList.vue', () => ({
  default: (props: { target: unknown }) => h('div', JSON.stringify(props.target)),
}))
let stage = 1,
  version = 3,
  allowed = true,
  reason = ''
const column = (id: number, code: string, name: string, terminal = 'N', won = 'N') => ({
  id,
  code,
  name,
  sort_no: id,
  probability: id === 3 ? 100 : 0,
  terminal_flag: terminal,
  won_flag: won,
})
beforeEach(() => {
  stage = 1
  version = 3
  allowed = true
  reason = ''
  vi.mocked(api).mockImplementation(async (path, method, body) => {
    if (path.startsWith('/data/crm_opportunity?'))
      return {
        total: 1,
        rows: [
          {
            id: 9,
            name: '云平台',
            assignee_id: 20,
            assignee_id_label: '王敏',
            account_id_label: '华信',
            loss_reason: reason,
            expected_amount: 100,
            probability: 30,
            stage_id: stage,
          },
        ],
      }
    if (path.startsWith('/data/crm_stage?'))
      return {
        total: 4,
        rows: [
          column(1, 'A', '接触'),
          column(2, 'OFFER', '方案'),
          column(3, 'WON', '赢单', 'Y', 'Y'),
          column(4, 'LOST', '输单', 'Y'),
        ],
      }
    if (path === '/meta/crm_opportunity')
      return {
        mask: 'AMQ',
        fields: [
          {
            key: 'loss_reason',
            mask: '1111111111',
            modifiable: true,
            physical: true,
            option_group: 5,
          },
        ],
      }
    if (path.startsWith('/data/sys_limitvalue?'))
      return { rows: [{ value: 'PRICE', description: '价格' }] }
    if (path === '/data/crm_opportunity/9' && method !== 'PATCH')
      return { id: 9, loss_reason: reason }
    if (path === '/data/crm_opportunity/9' && method === 'PATCH') {
      reason = (body as { loss_reason: string }).loss_reason
      version++
      return { id: 9 }
    }
    if (path === '/data/crm_opportunity/9/transitions') {
      if (method === 'POST') {
        if (!allowed) throw Error('当前状态、条件或角色不允许此流转')
        stage = Number((body as { target: string }).target)
        return { state: String(stage) }
      }
      return {
        source: String(stage),
        version: String(version),
        choices: allowed
          ? [
              { code: 'advance', target: '2' },
              { code: 'won', target: '3', confirmation: '确认赢单？' },
              ...(reason ? [{ code: 'lost', target: '4', confirmation: '确认输单？' }] : []),
            ]
          : [],
      }
    }
    throw Error('Unexpected ' + path)
  })
})
const modal = defineComponent({
  props: { visible: Boolean, title: { type: String, default: '' } },
  setup:
    (p, { slots }) =>
    () =>
      p.visible
        ? h('div', { role: 'dialog' }, [p.title, slots.default?.(), slots.footer?.()])
        : null,
})
let mounted: ReturnType<typeof createApp> | undefined
afterEach(() => {
  mounted?.unmount()
  vi.resetAllMocks()
})
async function render() {
  const host = document.createElement('div')
  const app = createApp(OpportunityBoard)
  mounted = app
  app.component('AModal', modal)
  app.mount(host)
  await vi.waitFor(() => expect(host.querySelector('.crm-card')).toBeTruthy())
  return host
}
function move(host: HTMLElement, id: number) {
  const select = host.querySelector<HTMLSelectElement>('.crm-move')!
  select.value = String(id)
  select.dispatchEvent(new Event('change'))
}
function button(host: HTMLElement, text: string) {
  return [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!
}
it('keeps a rejected drop in its source column and shows the server reason and remedy', async () => {
  allowed = false
  const host = await render()
  host.querySelector('.crm-card')!.dispatchEvent(new Event('dragstart'))
  host.querySelectorAll('.crm-column')[1]!.dispatchEvent(new Event('drop'))
  await vi.waitFor(() =>
    expect(host.querySelector('[role=alert]')?.textContent).toContain(
      '当前状态、条件或角色不允许此流转',
    ),
  )
  expect(host.querySelector('.crm-column .crm-card')?.textContent).toContain('云平台')
  expect(button(host, '新建报价')).toBeDefined()
  expect(api).toHaveBeenCalledWith('/data/crm_opportunity/9/transitions', 'POST', {
    source: '1',
    version: '3',
    code: '',
    target: '2',
    confirmed: false,
  })
})
it('requires a loss reason, saves through the form, then submits the refreshed G3 version', async () => {
  const host = await render()
  move(host, 4)
  await vi.waitFor(() => expect(button(host, '确认输单')?.disabled).toBe(true))
  const input = host.querySelector<HTMLSelectElement>('.crm-dialog select')!
  input.value = 'PRICE'
  input.dispatchEvent(new Event('change'))
  await nextTick()
  expect(host.querySelector<HTMLInputElement>('.crm-dialog input')?.disabled).toBe(true)
  button(host, '确认输单').click()
  await vi.waitFor(() =>
    expect(host.querySelectorAll('.crm-column')[3]?.querySelector('.crm-card')).toBeTruthy(),
  )
  expect(api).toHaveBeenCalledWith('/data/crm_opportunity/9', 'PATCH', { loss_reason: 'PRICE' })
  expect(api).toHaveBeenCalledWith('/data/crm_opportunity/9/transitions', 'POST', {
    source: '1',
    version: '4',
    code: 'lost',
    target: '4',
    confirmed: true,
  })
})
it('does not change a card on cancel, confirms the lock, then opens eligible quotes to generate a contract', async () => {
  const host = await render()
  move(host, 3)
  await vi.waitFor(() =>
    expect(host.querySelector('[role=dialog]')?.textContent).toContain('金额与阶段将锁定'),
  )
  button(host, '取消').click()
  await nextTick()
  expect(stage).toBe(1)
  move(host, 3)
  await vi.waitFor(() => expect(button(host, '确认赢单')).toBeDefined())
  button(host, '确认赢单').click()
  await vi.waitFor(() => expect(button(host, '生成合同')).toBeDefined())
  button(host, '生成合同').click()
  await nextTick()
  expect(host.textContent).toContain('"opportunity_id":9')
  expect(host.textContent).toContain('"quote_state":"ACCEPTED"')
})
