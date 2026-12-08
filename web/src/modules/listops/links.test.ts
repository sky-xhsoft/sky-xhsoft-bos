import { expect, it } from 'vitest'
import { portalLink } from './links'
it('converts only literal managed links and preserves configured parameter aliases', () => {
  expect(portalLink("javascript:pc.navigate('SYS_TABLE')", 'sys_dw_tools')).toEqual({
    kind: 'table',
    table: 'sys_table',
  })
  expect(
    portalLink('/object?form=sys_dw_tools&record=@ID@', 'sys_dw_tools', 23, 'form', 'record'),
  ).toEqual({ kind: 'object', table: 'sys_dw_tools', id: 23 })
  expect(portalLink('https://example.com/tool', 'sys_dw_tools')).toEqual({
    kind: 'external',
    url: 'https://example.com/tool',
  })
  for (const link of [
    'javascript:alert(1)',
    'data:text/html,<script>x</script>',
    'file:///tmp/tool',
    '/unknown/old.jsp',
  ])
    expect(portalLink(link, 'sys_dw_tools')).toEqual({ kind: 'unsupported' })
})
