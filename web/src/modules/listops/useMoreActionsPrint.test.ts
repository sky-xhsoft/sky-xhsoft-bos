import { createApp, defineComponent, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { api, type Model } from '../../api'
import { useMoreActions } from './useMoreActions'
import type { ListContext } from './context'
vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('@arco-design/web-vue', () => ({ Modal: { confirm: vi.fn() } }))
vi.mock('../../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
it('套打 lists JRXML and table templates together and prefers the own preference', async () => {
  let jrxmlPreferred = 't8'
  let tablePreferred = ''
  let jrxmlDenied = false
  vi.mocked(api).mockReset()
  vi.mocked(api).mockImplementation(async (path) => {
    if (path.endsWith('/capabilities')) return { export: true, schema: { fields: [] } }
    if (path === '/a/lists/example/templates')
      return { rows: [{ id: '3', values: { name: '表格' } }], preferred: tablePreferred }
    if (path === '/bc/print/example/templates') {
      if (jrxmlDenied) throw Error('无权限')
      return {
        templates: [
          { reference: 't8', name: '单据', type: 'O', fileurl: 'f', allow_fg: false },
          { reference: 't9', name: '清单', type: 'L', fileurl: 'f', allow_fg: false },
        ],
        preferred: jrxmlPreferred,
        default: 't8',
        notice: '',
      }
    }
    throw Error(path)
  })
  const mount = (object: boolean) => {
    let state!: ReturnType<typeof useMoreActions>
    const app = createApp(
      defineComponent({
        setup() {
          state = useMoreActions(
            {
              model: { name: 'example', fields: [], layouts: [] } as unknown as Model,
              object,
              context: {
                rows: [{ id: '1' }],
                selectedIds: ['1'],
                appliedQuery: {},
                hasUnsavedChanges: false,
              } as unknown as ListContext,
              total: 1,
              save: async () => true,
              discard: async () => {},
            },
            vi.fn(),
          )
          return () => null
        },
      }),
    )
    app.mount(document.createElement('div'))
    return { app, state: () => state }
  }
  const list = mount(false)
  try {
    await nextTick()
    await list.state().open('print')
    expect(list.state().jrxmlTemplates.value.map((t) => t.reference)).toEqual(['t8', 't9'])
    expect(list.state().jrxmlTemplate.value).toBe('t8')
    expect(list.state().templateID.value).toBeUndefined()
    // No own preference: the JRXML system default; an own table preference wins over it.
    jrxmlPreferred = ''
    list.state().close()
    await list.state().open('print')
    expect(list.state().jrxmlTemplate.value).toBe('t8')
    tablePreferred = '3'
    list.state().close()
    await list.state().open('print')
    expect(list.state().jrxmlTemplate.value).toBe('')
    expect(list.state().templateID.value).toBe('3')
    // No RE_REPORT rights: only table templates.
    jrxmlDenied = true
    list.state().close()
    await list.state().open('print')
    expect(list.state().jrxmlTemplates.value).toEqual([])
    expect(list.state().templateID.value).toBe('3')
  } finally {
    list.app.unmount()
  }
  jrxmlDenied = false
  jrxmlPreferred = 't8'
  const object = mount(true)
  try {
    await nextTick()
    await object.state().open('print')
    expect(object.state().jrxmlTemplates.value.map((t) => t.reference)).toEqual(['t8'])
  } finally {
    object.app.unmount()
  }
})
