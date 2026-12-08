import { crmRows } from './crm-fixture'
import { publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

test.use({ timezoneId: 'Asia/Shanghai' })

async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function call(page: Page, path: string, body?: unknown, method = body ? 'PATCH' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function column(page: Page, root: Locator, key: string) {
  const header = root.locator(`.ag-header-cell[col-id="${key}"]`)
  const scroll = root.locator('.ag-body-horizontal-scroll-viewport').first()
  const max = await scroll.evaluate((el) => el.scrollWidth - el.clientWidth)
  for (let left = 0; left <= max + 600; left += 600) {
    await scroll.evaluate(
      (el, left) => {
        el.scrollLeft = left
      },
      Math.min(left, max),
    )
    await page.waitForTimeout(80)
    if (await header.isVisible()) return header
  }
  await expect(header).toBeVisible()
  return header
}

test('报价明细按父记录展示产品和行金额', async ({ page }) => {
  await login(page)
  const { quote, line, product } = crmRows()
  await menu(page, 'crm_quote')
  await page.getByRole('button', { name: `打开记录 ${quote}`, exact: true }).click()
  const modal = page.locator('.record-modal:visible')
  await modal.getByRole('tab', { name: /报价行/ }).click()
  const child = modal.locator('.child-card-inline')
  await expect(child.locator(`.ag-row[row-id="${line}"]`)).toBeVisible()
  const row = await call(
    page,
    `/data/crm_quote_line/${line}?parent_table=crm_quote&parent_id=${quote}`,
  )
  expect(Number(row.product_id)).toBe(product)
  expect(Number(row.line_amount)).toBe(200)
})

test('CX-3 提醒时间按本地时区显示、带偏移保存并往返，DATE 保持原值', async ({ page }) => {
  test.setTimeout(120000)
  await login(page)
  // A fresh migrated database has no admin at the old demo INSERT; own the fixture.
  const created = await call(
    page,
    '/data/q4_test_fields',
    { name: 'CX3日期时间回归', start_date: '2026-11-15', remind_at: '2026-11-15T09:30:00+08:00' },
    'POST',
  )
  const path = `/data/q4_test_fields/${created.id}`
  const original = await call(page, path)
  expect(new Date(original.remind_at).toISOString()).toBe('2026-11-15T01:30:00.000Z')
  const modal = page.locator('.record-modal:visible')
  const localAuditTime = (value: string) =>
    page.evaluate(
      (value) =>
        new Intl.DateTimeFormat('sv-SE', {
          year: 'numeric',
          month: '2-digit',
          day: '2-digit',
          hour: '2-digit',
          minute: '2-digit',
          second: '2-digit',
        }).format(new Date(value)),
      value,
    )
  const saveRequest = () =>
    page.waitForRequest(
      (request) =>
        request.method() === 'PATCH' && new URL(request.url()).pathname === '/api' + path,
    )
  try {
    await menu(page, 'q4_test_fields')
    const list = page.locator('main .data-table').first()
    await expect(list.locator(`.ag-row[row-id="${created.id}"]`)).toBeVisible()
    await column(page, list, 'remind_at')
    const cell = list.locator(`.ag-row[row-id="${created.id}"] .ag-cell[col-id="remind_at"]`)
    await expect(cell).toHaveText('2026-11-15 09:30:00')
    await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
    const picker = modal.locator('[data-field-key="remind_at"] input')
    await expect(picker).toHaveValue('2026-11-15 09:30:00')
    await expect(modal.locator('.object-footer')).toContainText(
      await localAuditTime(original.creationdate),
    )
    await picker.click()
    await expect(page.locator('.arco-picker-panel-wrapper:visible')).toBeVisible()
    await picker.fill('2026-12-16 15:26:37')
    await expect(picker).toHaveValue('2026-12-16 15:26:37')
    await picker.press('Enter')
    await expect(modal.locator('.dirty-state')).toBeVisible()
    const objectSave = saveRequest()
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '保存', exact: true })
      .click()
    expect((await objectSave).postDataJSON().remind_at).toBe('2026-12-16T15:26:37+08:00')
    await expect
      .poll(async () => new Date((await call(page, path)).remind_at).toISOString())
      .toBe('2026-12-16T07:26:37.000Z')
    expect((await call(page, path)).start_date).toBe(original.start_date)
    await expect(picker).toHaveValue('2026-12-16 15:26:37')
    const saved = await call(page, path)
    await expect(modal.locator('.object-footer')).toContainText(
      await localAuditTime(saved.modifieddate),
    )
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    const modelRoute = (url: URL) =>
      url.pathname === '/api/meta/q4_test_fields' ||
      (url.pathname.startsWith('/api/data/q4_test_fields') &&
        url.searchParams.get('screen') === '1')
    await page.route(modelRoute, async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      const model = data.model ?? data
      model.display.object.defaultaction = 'VIEW'
      await route.fulfill({ response, json: data })
    })
    await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
    await expect(modal.locator('[data-field-key="remind_at"] .field-readonly')).toHaveText(
      '2026-12-16 15:26:37',
    )
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await page.unroute(modelRoute)
    await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
    await column(page, list, 'remind_at')
    const input = cell.locator('input')
    await expect(input).toHaveAttribute('type', 'datetime-local')
    await expect(input).toHaveAttribute('step', '1')
    await expect(input).toHaveValue('2026-12-16T15:26:37')
    await input.fill('2026-12-17T16:27:38')
    const inlineSave = saveRequest()
    await page.getByRole('button', { name: /^保存修改/ }).click()
    expect((await inlineSave).postDataJSON().remind_at).toBe('2026-12-17T16:27:38+08:00')
    await expect
      .poll(async () => new Date((await call(page, path)).remind_at).toISOString())
      .toBe('2026-12-17T08:27:38.000Z')
    await expect(input).toHaveValue('2026-12-17T16:27:38')
    expect((await call(page, path)).start_date).toBe(original.start_date)
    await page.screenshot({ path: `${process.env.VERIFY_DIR}/CX3-datetime-inline.png` })
    await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
    await expect(cell).toHaveText('2026-12-17 16:27:38')
    await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
    await expect(picker).toHaveValue('2026-12-17 16:27:38')
    await page.screenshot({ path: `${process.env.VERIFY_DIR}/CX3-datetime-object.png` })
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
  } finally {
    await call(page, path, undefined, 'DELETE')
  }
})
