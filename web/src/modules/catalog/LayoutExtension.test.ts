import { expect, it, vi } from 'vitest'
import { createApp, h, ref } from 'vue'
import LayoutExtension from './LayoutExtension.vue'
import { extensionContext, type ExtensionContext } from '../../views/extensionContext'
vi.mock('./LayoutSettings.vue', () => ({
  default: { props: ['table'], setup: (props: { table: string }) => () => h('span', props.table) },
}))
it('binds layout editing to the represented table, not the enclosing metadata table', () => {
  const host = document.createElement('div')
  const app = createApp(LayoutExtension, { table: 'sys_table', id: 10003 })
  app.provide(extensionContext, {
    editor: { model: ref({ mask: 'MQ' }), form: ref({ name: 'SYS_COLUMN' }) },
  } as unknown as ExtensionContext)
  app.mount(host)
  expect(host.textContent).toBe('sys_column')
  app.unmount()
})
