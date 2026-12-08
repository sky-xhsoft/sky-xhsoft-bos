/* eslint vue/one-component-per-file: "off" -- Inline menu and modal slots keep this test in jsdom. */
import { createApp, defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import {
  Alert,
  Button,
  Checkbox,
  Collapse,
  Input,
  InputNumber,
  Select,
  Space,
  Spin,
} from '@arco-design/web-vue'
import { api, type Model } from '../../api'
import MoreActions from './MoreActions.vue'

vi.mock('../../api', async (original) => ({ ...(await original<object>()), api: vi.fn() }))

it('导入换文件后查看历史结果保持只读，当前文件手动校验后才显示错误回报', async () => {
  const imports: string[] = []
  vi.mocked(api).mockImplementation(async (path, _method, body) => {
    if (path.endsWith('/capabilities'))
      return { create: true, modify: true, schema: { fields: [], unique_keys: [['id']] } }
    if (path.endsWith('/imports')) {
      const form = body as FormData
      const file = form.get('file') as File
      const { mode } = JSON.parse(String(form.get('options')))
      imports.push(mode)
      const parsed = { headers: ['名称'], sheet: file.name === 'clean.xlsx' ? '表一' : '表二' }
      if (mode === 'inspect') return parsed
      const rows = [{ index: 2, draft: { name: '示例' } }]
      return {
        ...parsed,
        plan: {
          id: 'preview',
          rows: file.name === 'clean.xlsx' ? rows : [...rows, { index: 12, error: '名称为必填项' }],
        },
      }
    }
    if (path === '/a/operations/previous-import')
      return {
        plan: { id: 'previous-import', kind: 'import', rows: [{ draft: { name: '旧记录' } }] },
        outcome: {
          state: 'done',
          found: 2,
          succeeded: 0,
          failed: 1,
          skipped: 1,
          rows: [
            { index: 9, success: false, error: '旧任务执行失败' },
            { index: 10, success: false, action: 'skipped', error: '旧任务校验错误' },
          ],
        },
      }
    if (path.endsWith('/errors')) return { id: 'error-file', filename: 'import-errors.csv' }
    throw new Error(path)
  })
  const host = document.createElement('div')
  document.body.append(host)
  const model: Model = {
    id: 1,
    name: 'example',
    label: '表',
    mask: 'AM',
    default_layout: 0,
    fields: [],
    layouts: [],
    tabs: [],
  }
  const app = createApp(MoreActions, {
    model,
    total: 0,
    save: async () => true,
    discard: async () => {},
  })
  for (const component of [
    Alert,
    Button,
    Checkbox,
    Collapse,
    Input,
    InputNumber,
    Select,
    Space,
    Spin,
  ])
    app.use(component)
  app.component(
    'ADropdown',
    defineComponent({
      emits: ['select'],
      setup(_, { emit }) {
        return () => h('button', { onClick: () => emit('select', 'import') }, '导入')
      },
    }),
  )
  app.component(
    'AModal',
    defineComponent({
      props: { visible: Boolean },
      setup(props, { slots }) {
        return () =>
          props.visible
            ? h('section', [slots.title?.(), slots.default?.(), slots.footer?.()])
            : null
      },
    }),
  )
  const button = (label: string) =>
    [...host.querySelectorAll('button')].find((control) => control.textContent?.trim() === label)

  const storageKey = 'a-operation-example'
  const previousOperation = sessionStorage.getItem(storageKey)
  sessionStorage.setItem(storageKey, 'previous-import')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(api).toHaveBeenCalled())
    button('导入')!.click()
    await vi.waitFor(() => expect(button('选择文件')).toBeDefined())
    expect(host.textContent).toContain('按模板整理数据后导入，先校验再写入')
    expect(host.textContent).toContain('仅按主键/业务键更新时可选')
    const keyPlaceholder = host.querySelector('[aria-label^="更新唯一键"]')
    expect(keyPlaceholder?.querySelector('input')?.disabled).toBe(true)
    expect(button('校验预览')?.disabled).toBe(true)

    const input = host.querySelector<HTMLInputElement>('input[type="file"]')!
    const openPicker = vi.spyOn(input, 'click')
    const picker = button('选择文件')!
    picker.focus()
    expect(document.activeElement).toBe(picker)
    picker.click()
    expect(openPicker).toHaveBeenCalledOnce()
    Object.defineProperty(input, 'files', {
      configurable: true,
      value: [new File(['data'], 'clean.xlsx')],
    })
    input.dispatchEvent(new Event('change'))
    await vi.waitFor(() => expect(host.textContent).toContain('工作表：表一'))
    expect(host.textContent).toContain('文件：clean.xlsx')
    expect(button('更换文件')).toBeDefined()
    expect(imports).toEqual(['inspect'])
    expect(button('开始导入')?.disabled).toBe(true)

    button('校验预览')!.click()
    await vi.waitFor(() => expect(button('开始导入（1 行）')?.disabled).toBe(false))
    expect(button('下载错误回报')).toBeUndefined()
    expect([...host.querySelectorAll('.io-step')].map((el) => el.textContent)).toEqual([
      '1',
      '2',
      '3',
    ])
    Object.defineProperty(input, 'files', { value: [] })
    input.dispatchEvent(new Event('change'))
    expect(imports).toEqual(['inspect', 'create'])

    const drop = new Event('drop', { bubbles: true, cancelable: true })
    Object.defineProperty(drop, 'dataTransfer', {
      value: { files: [new File(['data'], 'mixed.xlsx')] },
    })
    host.querySelector('.io-drop')!.dispatchEvent(drop)
    expect(drop.defaultPrevented).toBe(true)
    await vi.waitFor(() => expect(host.textContent).toContain('工作表：表二'))
    expect(host.textContent).toContain('文件：mixed.xlsx')
    expect(button('开始导入')?.disabled).toBe(true)

    button('查看上次任务结果')!.click()
    await vi.waitFor(() => expect(host.textContent).toContain('历史导入结果（只读）'))
    const history = host.querySelector('[aria-label="历史导入结果"]')
    expect(history?.textContent).toContain('旧任务执行失败')
    expect(history?.textContent).toContain('旧任务校验错误')
    expect(host.textContent).toContain('文件：mixed.xlsx')
    expect(host.querySelector('[aria-label="校验结果"]')).toBeNull()
    expect(button('开始导入')?.disabled).toBe(true)
    button('开始导入')!.click()
    expect(vi.mocked(api).mock.calls.some(([path]) => path.endsWith('/execute'))).toBe(false)

    button('校验预览')!.click()
    await vi.waitFor(() => expect(button('下载错误回报')).toBeDefined())
    expect(host.querySelector('.io-errors')?.textContent).toContain('第 12 行：名称为必填项')
    expect(host.querySelector('.io-stat-valid')?.textContent).toBe('1')
    expect(host.querySelector('.io-stat-invalid')?.textContent).toBe('1')
    expect(button('开始导入（1 行）')?.disabled).toBe(true)
    expect(imports).toEqual(['inspect', 'create', 'inspect', 'create'])
    button('关闭历史结果')!.click()
    await vi.waitFor(() => expect(host.querySelector('[aria-label="历史导入结果"]')).toBeNull())
    expect(button('开始导入（1 行）')?.disabled).toBe(true)

    const getFile = vi.fn().mockResolvedValue(new Response('错误回报'))
    const release = vi.fn()
    vi.stubGlobal('fetch', getFile)
    vi.stubGlobal(
      'URL',
      Object.assign(class extends URL {}, {
        createObjectURL: vi.fn().mockReturnValue('blob:report'),
        revokeObjectURL: release,
      }),
    )
    let downloaded: string | undefined
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      downloaded = this.download
    })
    vi.useFakeTimers()
    button('下载错误回报')!.click()
    await vi.advanceTimersByTimeAsync(1100)
    expect(api).toHaveBeenCalledWith('/a/operations/preview/errors')
    expect(getFile).toHaveBeenCalledWith('/api/a/files/error-file')
    expect(downloaded).toBe('import-errors.csv')
    expect(release).toHaveBeenCalledWith('blob:report')
  } finally {
    app.unmount()
    host.remove()
    if (previousOperation === null) sessionStorage.removeItem(storageKey)
    else sessionStorage.setItem(storageKey, previousOperation)
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    vi.resetAllMocks()
  }
})
