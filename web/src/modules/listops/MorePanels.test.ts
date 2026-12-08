import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import MoreOperationScope from './MoreOperationScope.vue'
import MoreImportPanel from './MoreImportPanel.vue'
import MorePrintPanel from './MorePrintPanel.vue'

let app: App | undefined
let host: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.restoreAllMocks()
})
function mount(render: () => ReturnType<typeof h>) {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({ render }).use(Arco)
  app.mount(host)
}
it('范围保留当前页/选中/全部计数，空选择与JRXML分别禁用，不自行纠正scope', async () => {
  const scope = reactive({
    value: 'result' as 'page' | 'selected' | 'result',
    selected: 0,
    disabled: true,
  })
  mount(() =>
    h(MoreOperationScope, {
      modelValue: scope.value,
      pageCount: 8,
      selectedCount: scope.selected,
      total: 32,
      disabledResult: scope.disabled,
      'onUpdate:modelValue': (v) => (scope.value = v),
    }),
  )
  const radios = () => [...host!.querySelectorAll<HTMLInputElement>('input[type=radio]')]
  expect(radios().map((r) => r.disabled)).toEqual([false, true, true])
  expect(radios()[2]!.checked).toBe(true)
  expect(host!.textContent).toContain('当前页（8）')
  expect(host!.textContent).toContain('全部结果（32）')
  scope.selected = 2
  scope.disabled = false
  await nextTick()
  radios()[1]!.click()
  await nextTick()
  expect(scope.value).toBe('selected')
  expect(host!.textContent).toContain('选中行（2）')
})
it('导入选择回传文件；错误与逐行跳过/后台门禁保留，不发送请求', async () => {
  const choose = vi.fn()
  const rows = Array.from({ length: 101 }, (_, i) => ({
    index: i + 1,
    error: i === 0 ? '无效字段' : undefined,
  }))
  mount(() =>
    h(MoreImportPanel, {
      sheet: 'Sheet1',
      plan: { id: 'p', rows } as never,
      invalidRows: [rows[0]!] as never,
      mode: 'create',
      uniqueKey: 'id',
      strategy: 'per-row',
      startRow: 2,
      startColumn: 1,
      skipRows: 0,
      separator: ',',
      ignoreEmpty: false,
      skipInvalid: false,
      background: false,
      onChooseFile: choose,
    }),
  )
  const input = host!.querySelector<HTMLInputElement>('input[type=file]')!
  const file = new File(['名称\n示例'], 'input.csv')
  Object.defineProperty(input, 'files', { value: [file] })
  const event = new Event('change', { bubbles: true })
  input.dispatchEvent(event)
  expect(choose).toHaveBeenCalledWith(file)
  expect(host!.textContent).toContain('第 1 行：无效字段')
  expect(host!.textContent).toContain('跳过错误行，只导入可导入的行')
  expect(host!.textContent).toContain('后台导入（完成后通知）')
})
it('表格打印iframe保留URL和公开print调用，撤掉artifact后旧frame不能再打印', async () => {
  const props = reactive({
    artifact: { id: 'f1', filename: '打印.html', rows: 1, size: 1 } as
      { id: string; filename: string; rows: number; size: number } | undefined,
  })
  let panel: InstanceType<typeof MorePrintPanel> | null = null
  mount(() =>
    h(MorePrintPanel, {
      ref: (v) => (panel = v as InstanceType<typeof MorePrintPanel>),
      canExport: false,
      jrxmlTemplates: [],
      templates: [],
      modelName: 'example',
      jrxmlIds: [],
      remember: false,
      artifact: props.artifact,
    }),
  )
  const frame = host!.querySelector('iframe')!
  expect(frame.getAttribute('src')).toBe('/api/a/files/f1?inline=1')
  const print = vi.spyOn(frame.contentWindow!, 'print').mockImplementation(() => {})
  panel!.print()
  expect(print).toHaveBeenCalledTimes(1)
  expect(host!.textContent).toContain('没有导出权限，表格模板不可用。')
  props.artifact = undefined
  await nextTick()
  panel!.print()
  expect(print).toHaveBeenCalledTimes(1)
})
