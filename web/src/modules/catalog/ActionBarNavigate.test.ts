import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import ActionBar from './ActionBar.vue'
import { api } from '../../api'

const state = vi.hoisted(() => ({
  code: 12,
  target: '{"kind":"page","page_key":"crm:board","props":{"table":"crm_opportunity"}}',
}))
vi.mock('../../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
vi.mock('../../api', () => ({
  api: vi.fn(async (path: string) => {
    if (path.includes('/execute')) return { code: state.code, message: '', target: state.target }
    return [
      {
        id: 7,
        label: '商机看板',
        placement: 'listmenuitem',
        save: '',
        comments: '',
        target: '',
        enabled: true,
        read_only: true,
        reason: '',
        parameters: [],
      },
    ]
  }),
}))

let app: App | undefined
let host: HTMLElement | undefined
afterEach(() => {
  app?.unmount()
  host?.remove()
})

// X2a: effect 12 carries the page target of a url action. The bar hands it to the shell as a
// navigation event, from a list menu item that needs no selected row.
it('列表菜单的页面目标动作在选择为空时也可执行，并把结构化目标交给外壳打开', async () => {
  host = document.createElement('div')
  document.body.append(host)
  const details: unknown[] = []
  const listen = (event: Event) => details.push((event as CustomEvent).detail)
  window.addEventListener('xhsky-navigate', listen)
  type Bar = { startByID: (id: number) => void }
  let items: { id: number; label: string; enabled: boolean }[] = []
  let bar: Bar | undefined
  app = createApp(
    defineComponent({
      setup() {
        return () =>
          h(ActionBar, {
            ref: (value) => {
              bar = (value as unknown as Bar | null) ?? undefined
            },
            table: 'crm_opportunity',
            placements: ['listmenuitem'],
            ids: [],
            menuInMore: true,
            onMenu: (value: typeof items) => {
              items = value
            },
          })
      },
    }),
  )
  app.use(ArcoVue).mount(host)
  try {
    await vi.waitFor(() => expect(items.map((item) => item.label)).toEqual(['商机看板']))
    expect(items[0]).toMatchObject({ id: 7, enabled: true })
    bar!.startByID(7)
    await vi.waitFor(() =>
      expect(details).toEqual([
        { kind: 'page', page_key: 'crm:board', props: { table: 'crm_opportunity' } },
      ]),
    )
    const call = vi.mocked(api).mock.calls.find(([path]) => path.includes('/execute'))
    expect(call?.slice(0, 3)).toEqual([
      '/b/actions/crm_opportunity/7/execute',
      'POST',
      expect.objectContaining({ ids: [], confirmed: true }),
    ])
  } finally {
    window.removeEventListener('xhsky-navigate', listen)
  }
})
