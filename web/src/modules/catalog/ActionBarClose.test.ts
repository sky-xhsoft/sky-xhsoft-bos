import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import { useCloseScope } from '../../components/common/closeScope'
import ActionBar from './ActionBar.vue'

const state = vi.hoisted(() => ({ code: 99 }))
vi.mock('../../components/common/messages', () => ({
  Message: { success: vi.fn(), warning: vi.fn() },
}))
vi.mock('../../api', () => ({
  api: vi.fn(async (path: string) => {
    if (path.includes('/execute')) return { code: state.code, message: '' }
    return [
      {
        id: 7,
        label: '关闭联系人',
        placement: 'objbutton',
        save: '',
        comments: '',
        target: '',
        enabled: true,
        reason: '',
        parameters: [],
      },
    ]
  }),
}))

let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})

// The action result "close" (code 99) must reach a host whose close handler refuses while
// the bar itself is busy (the object page's back()).
it('动作返回 99 时在释放忙碌状态后通知宿主关闭', async () => {
  state.code = 99
  const calls: boolean[] = []
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(
    defineComponent({
      setup() {
        const scope = useCloseScope(
          () => false,
          () => false,
        )
        return () =>
          h(ActionBar, {
            table: 'demo_contact',
            placements: ['objbutton'],
            ids: [1],
            record: 1,
            onClose: () => calls.push(scope.isBusy()),
          })
      },
    }),
  )
  app.use(ArcoVue).mount(host)
  await vi.waitFor(() => expect(host.textContent).toContain('关闭联系人'))
  host.querySelector<HTMLElement>('button.arco-btn')!.click()
  await vi.waitFor(() => expect(calls.length).toBe(1))
  await nextTick()
  expect(calls).toEqual([false])
})
