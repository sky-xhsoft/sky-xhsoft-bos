/* eslint-disable vue/one-component-per-file */
import Arco from '@arco-design/web-vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import ContainerHost from './ContainerHost.vue'
import {
  dispatchOpenContainer,
  createContainerScheduler,
  REFRESH_CONTAINER_EVENT,
} from '../../router/containerHost'

vi.mock('../../views/DataPage.vue', () => ({
  __esModule: true,
  default: defineComponent({
    name: 'MockDataPage',
    props: {
      table: { type: String, default: '' },
      record: { type: Object, default: undefined },
      initialTab: { type: String, default: '' },
      defaultValues: { type: Object, default: undefined },
      embedded: { type: Boolean, default: false },
    },
    setup(props) {
      return () =>
        h(
          'div',
          {
            class: 'mock-data-page',
            'data-table': props.table,
            'data-embedded': String(Boolean(props.embedded)),
            'data-tab': props.initialTab ?? '',
            'data-defaults': JSON.stringify(props.defaultValues ?? {}),
          },
          props.record ? `${props.record.table}:${props.record.id ?? 'new'}` : props.table,
        )
    },
  }),
}))

const host = document.createElement('div')
let app: ReturnType<typeof createApp> | undefined

const refreshHandlers: EventListener[] = []

afterEach(() => {
  for (const handler of refreshHandlers.splice(0)) {
    window.removeEventListener(REFRESH_CONTAINER_EVENT, handler)
  }
  app?.unmount()
  host.remove()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

describe('ContainerHost 5-container scheduler', () => {
  it('supports drawer-wide (720px), drawer-full (90%), modal (640px), push-route, and blank', async () => {
    const navigate = vi.fn()
    const openBlank = vi.fn()
    const scheduler = createContainerScheduler({
      navigate,
      openBlank,
      defaultAppKey: () => 'crm',
    })

    document.body.append(host)
    app = createApp({
      render: () => h(ContainerHost, { scheduler }),
    })
    app.use(Arco).mount(host)

    // 1. push-route
    await scheduler.open({
      url: 'custom:crm:board?table=crm_opportunity',
      container: 'push-route',
    })
    expect(navigate).toHaveBeenCalledWith('/app/crm/page/crm%3Aboard?table=crm_opportunity')

    // 2. blank
    await scheduler.open({
      url: 'record:crm_account?id=$ID$&tab=contacts',
      container: 'blank',
      context: { id: 10 },
    })
    expect(openBlank).toHaveBeenCalledWith('/app/crm/record/crm_account/10?tab=contacts')

    // 3. drawer-wide (720px)
    await scheduler.open({
      url: 'record:crm_account?id=$ID$&tab=contacts',
      container: 'drawer-wide',
      context: { id: 10 },
    })
    await vi.waitFor(() => {
      const wideDrawer = document.body.querySelector<HTMLElement>(
        '[data-container-type="drawer-wide"] .arco-drawer',
      )
      expect(wideDrawer?.style.width).toBe('720px')
      const page = document.body.querySelector('.mock-data-page')
      expect(page).not.toBeNull()
      expect(page?.getAttribute('data-tab')).toBe('contacts')
      expect(page?.getAttribute('data-embedded')).toBe('true')
    })

    // 4. drawer-full (90%)
    await scheduler.open({
      url: 'table:crm_account',
      container: 'drawer-full',
    })
    await vi.waitFor(() => {
      const fullDrawer = document.body.querySelector<HTMLElement>(
        '[data-container-type="drawer-full"] .arco-drawer',
      )
      expect(fullDrawer?.style.width).toBe('90%')
    })

    // 5. modal (640px)
    await scheduler.open({
      url: 'new:crm_contact?default.account_id=$ACCOUNT_ID$&onClose=refresh',
      container: 'modal',
      context: { accountId: 10 },
    })
    await vi.waitFor(() => {
      const modal = document.body.querySelector<HTMLElement>('.arco-modal.studio-container-modal')
      expect(modal?.style.width).toBe('640px')
      const pages = document.body.querySelectorAll('.mock-data-page')
      const newForm = pages[pages.length - 1]
      expect(newForm?.getAttribute('data-defaults')).toBe('{"account_id":10}')
    })
  })

  it('preserves underlying unsaved draft state across stacked drawer-wide overlays and refreshes onClose=refresh', async () => {
    const onRefresh = vi.fn()
    const refreshEvents: unknown[] = []
    const handler: EventListener = (e) => refreshEvents.push((e as CustomEvent).detail)
    refreshHandlers.push(handler)
    window.addEventListener(REFRESH_CONTAINER_EVENT, handler)

    const scheduler = createContainerScheduler({ defaultAppKey: () => 'crm' })

    const StatefulForm = defineComponent({
      props: {
        entryKey: { type: Number, required: true },
      },
      setup(props) {
        const draftName = ref('')
        return () =>
          h('div', { class: `layer-${props.entryKey}` }, [
            h('input', {
              class: `draft-input-${props.entryKey}`,
              value: draftName.value,
              onInput: (e: Event) => {
                draftName.value = (e.target as HTMLInputElement).value
              },
            }),
          ])
      },
    })

    document.body.append(host)
    app = createApp({
      render: () =>
        h(
          ContainerHost,
          { scheduler },
          {
            entry: ({ entry }: { entry: { key: number } }) =>
              h(StatefulForm, { entryKey: entry.key }),
          },
        ),
    })
    app.use(Arco).mount(host)

    const layer1 = await scheduler.open({
      url: 'record:crm_account?id=10',
      container: 'drawer-wide',
      title: '客户详情',
    })
    await nextTick()

    const input1 = document.body.querySelector<HTMLInputElement>(`.draft-input-${layer1!.key}`)!
    input1.value = '未保存草稿客户名称'
    input1.dispatchEvent(new Event('input'))
    await nextTick()

    const layer2 = await scheduler.open({
      url: 'new:crm_contact?default.account_id=$ACCOUNT_ID$&onClose=refresh',
      container: 'drawer-wide',
      context: { accountId: 10 },
      onRefresh,
      title: '新建联系人',
    })
    await nextTick()

    expect(scheduler.overlays.value).toHaveLength(2)
    expect(document.body.textContent).toContain('第 1 / 2 层')
    expect(document.body.textContent).toContain('第 2 / 2 层')

    // Close top drawer (layer 2)
    scheduler.close(layer2!.key)
    await nextTick()

    expect(scheduler.overlays.value).toHaveLength(1)
    expect(onRefresh).toHaveBeenCalledTimes(1)
    expect(refreshEvents).toHaveLength(1)

    // Layer 1 underlying form input & DOM instance must still be intact!
    const preservedInput = document.body.querySelector<HTMLInputElement>(
      `.draft-input-${layer1!.key}`,
    )
    expect(preservedInput).toBe(input1)
    expect(preservedInput?.value).toBe('未保存草稿客户名称')
  })

  it('opens overlays when xhsky-open-container event is dispatched', async () => {
    const scheduler = createContainerScheduler({ defaultAppKey: () => 'crm' })
    document.body.append(host)
    app = createApp({
      render: () => h(ContainerHost, { scheduler }),
    })
    app.use(Arco).mount(host)

    dispatchOpenContainer({
      url: 'portal:190752',
      container: 'drawer-wide',
      title: '工作门户',
    })
    await vi.waitFor(() => {
      expect(scheduler.overlays.value).toHaveLength(1)
      expect(document.body.textContent).toContain('工作门户')
    })
  })
})
