import { crmRows } from './crm-fixture'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function menu(page: Page, table: string) {
  const close = page.getByRole('button', { name: '关闭菜单', exact: true })
  if (await close.isVisible()) await close.click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
for (const width of [1440, 390]) {
  test(`CX6 自动合计、右侧条数、报价单打印工具栏 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await login(page)
    await menu(page, 'q4_test_fields')
    const footer = page.locator('.data-page-base .list-footer')
    const all = page.getByTestId('full-subtotal')
    await expect(all).toContainText('金额 14.64')
    await expect(page.getByTestId('list-subtotal').getByRole('button')).toHaveCount(0)
    const pager = page.locator('.data-page-base .list-pager')
    await expect(pager.locator('.page-navigation > [data-testid="page-range"]')).toContainText(
      '第 1–2 条，共 2 条',
    )
    expect(await footer.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    const nav = (await pager.locator('.page-navigation').boundingBox())!
    const range = (await pager.getByTestId('page-range').boundingBox())!
    expect(range.x).toBeGreaterThanOrEqual(nav.x)
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/CX6-auto-total-${width}.png`,
      animations: 'disabled',
    })
    const refreshed = page.waitForResponse(
      (r) => r.url().includes('/api/data/q4_test_fields?') && r.url().includes('subtotal=only'),
    )
    await footer.getByRole('button', { name: '刷新', exact: true }).click()
    await refreshed
    await expect(all).toContainText('金额 14.64')
    const queryName = page
      .locator('.query-card')
      .getByRole('textbox', { name: '名称', exact: true })
    const filtered = page.waitForResponse(
      (r) => r.url().includes('subtotal=only') && r.url().includes('q4_test_fields'),
    )
    await queryName.fill('CX6-不存在的名称')
    await queryName.press('Enter')
    await filtered
    await expect(all).toContainText('金额 0.00')
    await footer.getByRole('button', { name: '清除过滤', exact: true }).click()
    await expect(all).toContainText('金额 14.64')
    const unconfigured = await (
      await page.request.get('/api/bc/print/q4_test_fields/templates')
    ).json()
    expect(unconfigured.templates).toEqual([])
    await expect(
      page.locator('.template-toolbar').getByRole('button', { name: '打印', exact: true }),
    ).toHaveCount(0)
    await menu(page, 'crm_quote')
    const templates = page.waitForResponse((r) =>
      r.url().endsWith('/api/bc/print/crm_quote/templates'),
    )
    await page.getByRole('button', { name: `打开记录 ${crmRows().quote}`, exact: true }).click()
    await templates
    const object = page.locator('.record-modal:visible')
    const toolbar = object.locator('.object-toolbar')
    await expect(toolbar.getByRole('button', { name: '保存', exact: true })).toBeVisible()
    await expect(toolbar.getByRole('button', { name: '打印', exact: true })).toBeVisible()
    expect(await toolbar.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/CX6-quote-toolbar-${width}.png`,
      animations: 'disabled',
    })
  })
}

test('CX6 总合计延迟/失败不阻塞列表，只显示最新查询的合计', async ({ page }) => {
  let call = 0
  let releaseOld!: () => void
  await page.route('**/api/data/q4_test_fields?*', async (route) => {
    if (new URL(route.request().url()).searchParams.get('subtotal') !== 'only')
      return route.continue()
    call++
    if (call === 1) {
      await new Promise<void>((resolve) => {
        releaseOld = resolve
      })
      await route.fulfill({ json: { subtotal: { amount: 1 } } })
    } else if (call === 2) await route.fulfill({ json: { subtotal: { amount: 99 } } })
    else await route.fulfill({ status: 500, json: { error: '合计暂时不可用' } })
  })
  await login(page)
  await menu(page, 'q4_test_fields')
  await expect(page.getByTestId('list-subtotal').getByRole('status')).toHaveText('总合计加载中…')
  await expect(page.getByRole('button', { name: /^打开记录 / }).first()).toBeVisible()
  const footer = page.locator('.data-page-base .list-footer')
  // A different page-size URL also avoids GET in-flight coalescing with the pending total.
  await page
    .locator('.data-page-base .list-pager')
    .getByRole('combobox', { name: '每页行数' })
    .selectOption('10')
  await expect(page.getByTestId('full-subtotal')).toContainText('金额 99.00')
  releaseOld()
  await expect(page.getByTestId('full-subtotal')).toContainText('金额 99.00')
  const failed = page.waitForResponse(
    (r) => r.url().includes('subtotal=only') && r.status() === 500,
  )
  await footer.getByRole('button', { name: '刷新', exact: true }).click()
  await failed
  await expect(page.getByTestId('full-subtotal')).toHaveCount(0)
  await expect(page.getByTestId('list-subtotal').getByRole('status')).toHaveCount(0)
  await expect(page.locator('.data-table > .error-alert')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^打开记录 / }).first()).toBeVisible()
})
