import { describe, expect, it } from 'vitest'
import { resolveTablePage } from './tablePages'

describe('published table pages', () => {
  it('resolves each registered declaration to its own component', () => {
    const commands = resolveTablePage('page:system-commands')
    const portal = resolveTablePage('page:portal')
    expect(resolveTablePage('page:managed', { table: 'sys_portal' })?.component).toBeDefined()
    expect(resolveTablePage('crm:home')?.component).toBeDefined()
    expect(resolveTablePage('crm:board?table=crm_opportunity')?.component).toBeDefined()
    expect(resolveTablePage('report:5?template=1', { table: 'ba_report_5' })?.routed).toBe(true)
    expect(commands?.component).toBeDefined()
    expect(portal?.component).toBeDefined()
    expect(commands?.component).not.toBe(portal?.component)
  })

  it.each([
    undefined,
    '',
    'page:',
    'page:managed',
    'page:missing',
    'PAGE:system-commands',
    'page:system-commands:_blank',
    'page:constructor',
    'page:__proto__',
    'page:../../modules/catalog/SystemCommands.vue',
    'javascript:alert(1)',
    'https://example.com/resource:_blank',
    '/?control-demo-link=1:_blank',
  ])('leaves the generic list in place for %s', (value) => {
    expect(resolveTablePage(value)).toBeUndefined()
  })
})
