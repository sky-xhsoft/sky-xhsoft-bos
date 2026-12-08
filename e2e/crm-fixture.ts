import type { Page } from '../web/node_modules/@playwright/test/index.mjs'
import { e2eSQL, publishMetadata } from './meta-publish'

// The sample installer allocates the form, report and record IDs in the target database.
export function crmRows() {
  const raw = e2eSQL(`
    select json_build_object(
      'account', a.id, 'contact', c.id, 'preference', p.id,
      'quote', q.id, 'line', l.id, 'product', l.product_id
    ) from crm_account a
    join crm_contact c on c.account_id=a.id and c.name='夹具联系人甲'
    join crm_contact_pref p on p.contact_id=c.id
    join crm_quote q on q.account_id=a.id and q.contact_id=c.id
    join crm_quote_line l on l.quote_id=q.id and l.line_no=10
    where a.name='夹具客户甲' order by q.id limit 1`)
  return JSON.parse(raw) as {
    account: number
    contact: number
    preference: number
    quote: number
    line: number
    product: number
  }
}

export function crmReports() {
  const ids = e2eSQL(`
    select json_object_agg(t.name,t.id) from re_v_cxtab t
    join re_v_cxtab_category c on t.re_cxtab_category_id=c.id
    where c.name='客户关系分析' and t.reporttype='S'`)
  return JSON.parse(ids) as Record<string, number>
}

export function crmQuoteTemplate() {
  return Number(
    e2eSQL(
      "select local_id from xhsky_package_item where package_key='crm' and stable_key='print.quote'",
    ),
  )
}

export function crmItem(key: string) {
  if (!/^[a-z_]+(?:\.[a-z_]+)*$/.test(key)) throw new Error('Invalid CRM fixture key')
  const id = Number(
    e2eSQL(
      `select local_id from xhsky_package_item where package_key='crm' and stable_key='${key}'`,
    ),
  )
  if (!Number.isSafeInteger(id) || id <= 0) throw new Error(`Missing CRM fixture: ${key}`)
  return id
}

// The distributed example auto-approves a matching phase. Tests that exercise
// manual approval temporarily make that phase wait for the configured reviewer.
export async function enableManualQuoteApproval(page: Page) {
  const form = crmItem('crm_quote')
  const phase = Number(
    e2eSQL(`select h.id from au_phase h join au_process p on p.id=h.au_process_id
      where p.sys_table_id=${form} and p.name='CRM 报价超额或超折扣审批' and h.name='主管审批'`),
  )
  if (!Number.isSafeInteger(phase) || phase <= 0) throw new Error('Missing CRM approval phase')
  const path = `/api/data/au_phase/${phase}`
  const { csrf } = await (await page.request.get('/api/me')).json()
  async function current() {
    const response = await page.request.get(path)
    if (!response.ok()) throw new Error(`Read CRM approval phase: HTTP ${response.status()}`)
    return response.json()
  }
  async function setAction(action: string) {
    const { version } = await current()
    const response = await page.request.patch(path, {
      data: { _version: version, succ_action: action },
      headers: { 'X-XHSKY-CSRF': csrf, Origin: new URL(page.url()).origin },
    })
    if (!response.ok()) throw new Error(`Set CRM approval phase: ${await response.text()}`)
    await publishMetadata(page)
  }
  const original = (await current()).succ_action
  const restore = async () => {
    if ((await current()).succ_action !== original) await setAction(original)
  }
  try {
    if (original !== 'W') await setAction('W')
  } catch (error) {
    await restore()
    throw error
  }
  return restore
}
