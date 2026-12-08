import { afterEach, expect, it } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import AuditSlotTable from './AuditSlotTable.vue'
import AuditDecisionToolbar from './AuditDecisionToolbar.vue'
import AuditComments from './AuditComments.vue'
import AuditDocumentSummary from './AuditDocumentSummary.vue'
import AuditLogSummary from './AuditLogSummary.vue'
import type { Detail, Slot, WorkflowLabels } from './runtime'
// Labels come from the option groups bound to the document's lifecycle fields.
const labels: WorkflowLabels = {
  status: { 1: '未提交', 2: '已提交', 3: '待审批' },
  au_state: { W: '待批', A: '批准', R: '驳回', C: '取消' },
  execution: { failed: '失败', reversed: '已取消提交', succeeded: '完成' },
}
let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
})
function mount(render: () => ReturnType<typeof h>) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({ render }).use(Arco)
  app.mount(host)
}
it('审核人表只在历史包含指派记录，状态映射且意见按文字转义', async () => {
  const state = reactive({ history: false })
  mount(() =>
    h(AuditSlotTable, {
      slots: [
        {
          id: 1,
          originalName: '原审批人',
          assigneeName: '代办人',
          actorName: '操作者',
          state: 'R',
          comments: '<b>不同意</b>',
          assign_note: '委派',
        },
      ] as Slot[],
      labels,
      includeAssignment: state.history,
    }),
  )
  expect(host!.querySelectorAll('th')).toHaveLength(5)
  expect(host!.textContent).toContain('驳回')
  expect(host!.textContent).toContain('<b>不同意</b>')
  expect(host!.querySelector('b')).toBeNull()
  state.history = true
  await nextTick()
  expect(host!.querySelectorAll('th')).toHaveLength(6)
  expect(host!.textContent).toContain('委派')
})
it('工具栏保留canDecide/busy分别控制；可批时忙碌不额外禁用批复输入', async () => {
  const state = reactive({ canDecide: false, busy: false, comments: '原批复' })
  mount(() =>
    h(AuditDecisionToolbar, { ...state, 'onUpdate:comments': (v) => (state.comments = v) }),
  )
  const buttons = () => [...host!.querySelectorAll<HTMLButtonElement>('button')]
  const input = () => host!.querySelector<HTMLInputElement>('input')!
  expect(
    buttons()
      .slice(0, 2)
      .every((b) => b.disabled),
  ).toBe(true)
  expect(input().disabled).toBe(true)
  state.canDecide = true
  state.busy = true
  await nextTick()
  expect(buttons()[2]!.disabled).toBe(true)
  expect(input().disabled).toBe(false)
  input().value = '修改批复'
  input().dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(state.comments).toBe('修改批复')
})
it('批注保留空白禁用与原文本/操作者差异，不混淆审批批复', async () => {
  const state = reactive({ note: '  ', busy: false, added: 0 })
  mount(() =>
    h(AuditComments, {
      comments: [
        {
          id: 1,
          content: '<script>文本</script>',
          originalName: '甲',
          actorName: '乙',
          creationdate: '',
        },
      ],
      note: state.note,
      busy: state.busy,
      'onUpdate:note': (v) => (state.note = v),
      onAdd: () => state.added++,
    }),
  )
  expect(host!.querySelector('script')).toBeNull()
  expect(host!.textContent).toContain('操作者 乙')
  const button = () => host!.querySelector<HTMLButtonElement>('button')!
  expect(button().disabled).toBe(true)
  const input = host!.querySelector('textarea')!
  input.value = '新批注'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  button().click()
  expect(state.note).toBe('新批注')
  expect(state.added).toBe(1)
})
it('普通单据保留状态印章，表头字段取已发布模型；日志保留执行失败提示', () => {
  const detail = {
    document: { id: 1, name: '订单', status: 3, au_state: 'W', round_no: 2, isactive: 'N' },
    comments: [],
    phases: [],
    table: 'example',
    labels,
  } as unknown as Detail
  mount(() =>
    h('div', [
      h(AuditDocumentSummary, { detail, documentTitle: '订单' }),
      h(AuditLogSummary, {
        document: detail.document,
        labels,
        execution: { state: 'failed', message: '提交失败', attempts: 1 },
      }),
    ]),
  )
  expect(host!.querySelector('.d-stamp')!.textContent?.trim()).toBe('待审批')
  expect(host!.querySelector('[aria-label="只读金额"]')).toBeNull()
  expect(host!.textContent).toContain('提交程序：失败')
  expect(host!.textContent).toContain('提交失败')
  expect(host!.textContent).toContain('可用：否')
  expect(host!.textContent).toContain('待批')
})

it('流程模板表头使用已发布字段标签，无 DK 时以 AK 为标题', () => {
  const detail = {
    document: { id: 1, name: '模板甲', status: 2, au_state: 'A', round_no: 1 },
    comments: [],
    phases: [],
    table: 'au_process_tpl',
    labels: { status: { 2: '提交' }, au_state: labels.au_state },
  } as unknown as Detail
  mount(() =>
    h(AuditDocumentSummary, {
      detail,
      headerField: { key: 'name', label: '名称', mask: '1111111111' } as never,
      documentTitle: '模板甲',
    }),
  )
  expect(host!.querySelector('[aria-label="名称"]')).not.toBeNull()
  expect(host!.querySelector('.d-stamp')!.textContent?.trim()).toBe('提交')
  expect(host!.textContent).not.toContain('金额')
  expect(host!.textContent).not.toContain('备注')
})
