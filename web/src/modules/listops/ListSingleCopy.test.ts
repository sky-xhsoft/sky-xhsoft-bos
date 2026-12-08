/* eslint vue/one-component-per-file: "off" -- Render the grid and modal slots without a browser layout. */
import { createApp, defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import ArcoVue from '@arco-design/web-vue'
import { api } from '../../api'
import DataTable from '../../components/list/DataTable.vue'

vi.mock('../../api', async (original) => ({ ...(await original<object>()), api: vi.fn() }))
vi.mock('../../components/list/ListGrid.vue', () => ({
  default: defineComponent({
    props: { rows: { type: Array, required: true } },
    emits: ['select'],
    setup(props, { emit }) {
      return () => h('button', { onClick: () => emit('select', props.rows) }, '选择来源')
    },
  }),
}))
vi.mock('../../components/object/RecordDialogBody.vue', () => ({ default: { render: () => null } }))

const retryCases = it.each(['复制保存请求中断', '名称冲突'])
retryCases('%s后保持表单原样重试，成功后可从同一来源继续复制', async (failure) => {
  const model = { name: 'child', label: '明细', mask: 'QA', fields: [], tabs: [], layouts: [] }
  const row = { id: 7, name: '来源名称' }
  let plans = 0
  let saves = 0
  const attempts: { key: string }[] = []
  let conflict = true
  let rejectedKey: string | undefined
  vi.mocked(api).mockImplementation(async (path, _method, body) => {
    if (path.startsWith('/b/actions/')) return []
    if (path.startsWith('/meta/')) return model
    if (path.includes('screen=1'))
      return {
        model,
        rows: [row],
        total: 1,
        query: { filter: { name: '来源' }, sort: '', direction: '', page_size: 10 },
      }
    if (path.endsWith('/capabilities')) return { create: true, schema: { fields: [] } }
    if (path.endsWith('/plans/copy')) {
      expect(body).toEqual({ query: { ids: ['7'], parent: { table: 'master', id: '13' } } })
      return { id: ++plans, rows: [{ draft: { memo: 'draft-' + plans } }] }
    }
    if (path.endsWith('/execute')) {
      expect(body).toMatchObject({ rows: [{ memo: 'draft-' + plans }], include_details: false })
      const attempt = body as { key: string }
      attempts.push(attempt)
      if (failure === '复制保存请求中断' && attempts.length === 1) throw new Error(failure)
      if (failure === '名称冲突' && (conflict || attempt.key === rejectedKey)) {
        rejectedKey = attempt.key
        return { state: 'failed', rows: [{ success: false, error: failure }] }
      }
      return { rows: [{ success: true, id: String(20 + ++saves) }] }
    }
    if (path.startsWith('/data/child?')) return { rows: [row], total: 1 }
    return {}
  })
  const host = document.createElement('div')
  const open = vi.fn()
  const app = createApp(DataTable, {
    table: 'child',
    parent: { table: 'master', id: 13 },
    onOpen: open,
  })
  app.use(ArcoVue)
  app.component(
    'ADropdown',
    defineComponent({
      emits: ['select'],
      setup(_, { emit }) {
        return () => h('button', { onClick: () => emit('select', 'copy') }, '菜单复制')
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
  const click = (label: string) => {
    const container = label === '保存' ? host.querySelector('.object-toolbar')! : host
    const el = [...container.querySelectorAll<HTMLElement>('button,a')].find(
      (el) => el.textContent?.trim() === label,
    )
    expect(el, label).toBeTruthy()
    el!.click()
  }
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('选择来源'))
    await vi.waitFor(() => expect(host.textContent).toContain('第 1–1 条'))
    click('选择来源')
    await vi.waitFor(() => expect(host.textContent).toContain('已选 1 条'))
    click('菜单复制')
    await vi.waitFor(() => expect(host.textContent).toContain('保存并继续复制'))
    expect(host.querySelector('.object-path')?.textContent).toContain('列表')
    click('保存并继续复制')
    await vi.waitFor(() => expect(host.textContent).toContain(failure))
    expect(plans).toBe(1)
    expect(host.textContent).not.toContain('已新增 1 条记录')
    conflict = false
    click('保存并继续复制')
    await vi.waitFor(() => expect(plans).toBe(2))
    await vi.waitFor(() => expect(host.textContent).toContain('保存并继续复制'))
    click('保存')
    await vi.waitFor(() => expect(host.textContent).toContain('新记录不在当前筛选结果中'))
    await vi.waitFor(() => expect(host.querySelector('.object-toolbar')).toBeNull())
    expect(host.textContent).toContain('已新增 1 条记录（复制自 来源名称 #7）')
    click('打开新记录')
    expect(open).toHaveBeenCalledWith(22)
    click('再复制一条')
    await vi.waitFor(() => expect(plans).toBe(3))
    expect(saves).toBe(2)
    if (failure === '名称冲突') {
      expect(attempts[1]!.key).not.toBe(attempts[0]!.key)
      expect({ ...attempts[1], key: attempts[0]!.key }).toEqual(attempts[0])
    } else expect(attempts[1]).toEqual(attempts[0])
    expect(attempts[2]).not.toEqual(attempts[1])
  } finally {
    app.unmount()
  }
})
