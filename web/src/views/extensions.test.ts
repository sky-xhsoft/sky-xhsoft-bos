import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { createApp, h } from 'vue'
import type { Model } from '../api'
import { createExtensionRegistry, resolveExtension } from './extensions'
import { DataPage, resolveTableView } from './registry'
const declarations = JSON.parse(
  readFileSync('../server/internal/meta/presentation.json', 'utf8'),
) as Record<string, Record<string, string | boolean>>
const model = (ui: Record<string, string | boolean>) => ({ ui }) as Model

describe('metadata extension registry', () => {
  it('mounts the declared component at the declared position, independent of table name', () => {
    const action = () => h('button', '插件动作')
    const resolve = createExtensionRegistry({ test: { tableExtensions: { action } } })
    const declaration = model({ 'object-actions': 'action' })
    const root = document.createElement('div')
    const app = createApp({ render: () => h(resolve(declaration, 'object-actions')!) })
    app.mount(root)
    expect(root.querySelector('button')?.textContent).toBe('插件动作')
    expect(resolve(declaration, 'toolbar')).toBeUndefined()
    expect(resolve(model({ toolbar: 'unregistered-script' }), 'toolbar')).toBeUndefined()
    expect(resolve(undefined, 'toolbar')).toBeUndefined()
    app.unmount()
  })
  it('renders coexisting extensions in published priority order', () => {
    const resolve = createExtensionRegistry({
      test: {
        tableExtensions: {
          first: () => h('span', 'A'),
          second: () => h('span', 'B'),
        },
      },
    })
    const host = document.createElement('div')
    const bound = { extensions: { 'object-details': ['second', 'first'] } } as unknown as Model
    const app = createApp(resolve(bound, 'object-details')!)
    app.mount(host)
    expect(host.textContent).toBe('BA')
    app.unmount()
  })
  it('rejects duplicate keys', () => {
    const component = () => null
    expect(() =>
      createExtensionRegistry({
        a: { tableExtensions: { key: component } },
        b: { tableExtensions: { key: component } },
      }),
    ).toThrow('重复模板扩展')
  })
  it('resolves every published plugin and sends all former wrapper entries to DataPage', () => {
    for (const [table, ui] of Object.entries(declarations)) {
      expect(resolveTableView(table), table).toBe(DataPage)
      for (const placement of Object.keys(ui).filter(
        (key) => !['notice', 'lock-status', 'object-title'].includes(key),
      )) {
        expect(resolveExtension(model(ui), placement), `${table}: ${placement}`).toBeDefined()
      }
    }
  })
  it('keeps business table names and business plugin imports out of DataPage', () => {
    const source = readFileSync('src/views/DataPage.vue', 'utf8')
    for (const table of Object.keys(declarations)) expect(source).not.toContain(`'${table}'`)
    expect(source).not.toMatch(/modules\/[acdf]\//)
    expect(source).not.toContain('ObjectManagement')
    expect(source).not.toContain('ConfigActions')
  })
})
