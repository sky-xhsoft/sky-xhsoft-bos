import { describe, expect, it } from 'vitest'
import {
  normalizePageKey,
  parseNavUrl,
  resolveUrlPlaceholders,
  toNavigationTarget,
  toRouteLocation,
  tryParseNavUrl,
} from './urlProtocol'

describe('urlProtocol placeholder substitution', () => {
  it('substitutes $ID$, $ACCOUNT_ID$, $SELECTED_IDS$, and $USER_ID$', () => {
    const template =
      'record:crm_contact?id=$ID$&tab=quotes&account=$ACCOUNT_ID$&selected=$SELECTED_IDS$&user=$USER_ID$'
    expect(
      resolveUrlPlaceholders(template, {
        id: 42,
        accountId: 10,
        selectedIds: [101, 102, 103],
        userId: 7,
      }),
    ).toBe('record:crm_contact?id=42&tab=quotes&account=10&selected=101,102,103&user=7')
  })

  it('falls back to record.id / record.account_id and clears missing tokens', () => {
    expect(
      resolveUrlPlaceholders('new:crm_contact?default.account_id=$ACCOUNT_ID$&default.ref=$ID$', {
        record: { id: 88, account_id: 19 },
      }),
    ).toBe('new:crm_contact?default.account_id=19&default.ref=88')

    expect(
      resolveUrlPlaceholders(
        'new:crm_contact?default.account_id=$ACCOUNT_ID$&default.u=$USER_ID$',
        {},
      ),
    ).toBe('new:crm_contact?default.account_id=&default.u=')
  })
})

describe('urlProtocol parsing and normalization', () => {
  it('parses table: and list: alias with optional layout and filter params', () => {
    expect(parseNavUrl('table:SYS_Portal?layout=3')).toEqual({
      kind: 'table',
      table: 'sys_portal',
      layout: 3,
      layoutKey: '3',
      layoutId: 3,
    })

    expect(parseNavUrl('table:crm_opportunity?layout=kanban_default')).toEqual({
      kind: 'table',
      table: 'crm_opportunity',
      layout: 'kanban_default',
      layoutKey: 'kanban_default',
    })

    expect(parseNavUrl('list:crm_contact?account_id=$ACCOUNT_ID$', { accountId: 10 })).toEqual({
      kind: 'table',
      table: 'crm_contact',
      alias: 'list',
      filter: { account_id: '10' },
    })
  })

  it('parses portal: and report: targets', () => {
    expect(parseNavUrl('portal:190752')).toEqual({
      kind: 'portal',
      portalId: '190752',
      id: 190752,
    })
    expect(parseNavUrl('portal:crm_home')).toEqual({
      kind: 'portal',
      portalId: 'crm_home',
    })
    expect(parseNavUrl('report:5')).toEqual({
      kind: 'report',
      reportId: 5,
      boundTemplate: false,
    })
    expect(parseNavUrl('report:5?template=1')).toEqual({
      kind: 'report',
      reportId: 5,
      boundTemplate: true,
    })
  })

  it('parses <ns>:<name> pages and normalizes custom:<ns>:<name> alias', () => {
    expect(normalizePageKey('custom:crm:home')).toBe('crm:home')
    expect(normalizePageKey('crm:board')).toBe('crm:board')

    expect(parseNavUrl('crm:home')).toEqual({
      kind: 'page',
      pageKey: 'crm:home',
      namespace: 'crm',
      name: 'home',
      props: {},
      normalizedFromCustom: false,
    })

    expect(
      parseNavUrl('custom:crm:board?table=crm_opportunity&limit=20&live=true&user=$USER_ID$', {
        userId: 9,
      }),
    ).toEqual({
      kind: 'page',
      pageKey: 'crm:board',
      namespace: 'crm',
      name: 'board',
      props: { table: 'crm_opportunity', limit: 20, live: true, user: 9 },
      normalizedFromCustom: true,
    })

    expect(parseNavUrl('page:system-commands')).toEqual({
      kind: 'page',
      pageKey: 'page:system-commands',
      namespace: 'page',
      name: 'system-commands',
      props: {},
      normalizedFromCustom: false,
    })
  })

  it('parses record: and new: targets with placeholders, typed defaults, and onClose=refresh', () => {
    expect(parseNavUrl('record:crm_account?id=$ID$&tab=contacts', { id: 10 })).toEqual({
      kind: 'record',
      table: 'crm_account',
      id: 10,
      tab: 'contacts',
    })

    expect(
      parseNavUrl(
        'new:crm_contact?default.account_id=$ACCOUNT_ID$&default.code=007&default.primary=true&onClose=refresh',
        { accountId: 55 },
      ),
    ).toEqual({
      kind: 'new',
      table: 'crm_contact',
      defaults: {
        account_id: 55,
        code: '007',
        primary: true,
      },
      onClose: 'refresh',
    })
  })

  it('rejects malformed, reserved, and unsafe protocol inputs', () => {
    for (const bad of [
      '',
      'https://example.com',
      'javascript:alert(1)',
      'table:1x',
      'table:crm_account?layout=',
      'portal:-1',
      'portal:05',
      'report:05',
      'report:5?layout=1',
      'crm:Home',
      'crm:home?onClick=hack',
      'crm:home?constructor=x',
      'crm:home?a=1&a=2',
      'page:managed',
      'record:crm_account',
      'record:crm_account?id=',
      'new:crm_contact?default.__proto__=1',
    ]) {
      expect(tryParseNavUrl(bad).ok).toBe(false)
    }
  })

  it('converts parsed targets to NavigationTarget and HTML5 route locations', () => {
    const board = parseNavUrl('custom:crm:board?table=crm_opportunity')
    expect(toNavigationTarget(board)).toEqual({
      kind: 'page',
      page_key: 'crm:board',
      props: { table: 'crm_opportunity' },
      table: 'crm:board',
    })
    expect(toRouteLocation(board, 'crm')).toBe('/app/crm/page/crm%3Aboard?table=crm_opportunity')

    const record = parseNavUrl('record:crm_account?id=10&tab=contacts')
    expect(toRouteLocation(record, 'crm')).toBe('/app/crm/record/crm_account/10?tab=contacts')

    const created = parseNavUrl('new:crm_contact?default.account_id=10&onClose=refresh')
    expect(toRouteLocation(created, 'crm')).toBe(
      '/app/crm/record/crm_contact/new?default.account_id=10&onClose=refresh',
    )

    const report = parseNavUrl('report:5?template=1')
    expect(toRouteLocation(report, 'report')).toBe('/app/report/report/5?template=1')

    const portal = parseNavUrl('portal:190752')
    expect(toRouteLocation(portal, 'crm')).toBe('/app/crm/portal/190752')
  })
})
