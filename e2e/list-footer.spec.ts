import { crmRows } from './crm-fixture'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import type { Model } from '../web/src/api'
import { revealMenu } from './menu'

async function menu(page: Page, table: string) {
  const closeMenu = page.getByRole('button', { name: '关闭菜单', exact: true })
  if (await closeMenu.isVisible()) await closeMenu.click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function capture(page: Page, name: string, width: number, footer: Locator) {
  await footer.scrollIntoViewIfNeeded()
  await expect(footer).toBeVisible()
  // The table may scroll its columns; the footer and page must fit the viewport.
  expect(await footer.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  if (width === 390 && name.startsWith('demo-')) {
    expect((await footer.boundingBox())!.height).toBeLessThanOrEqual(140)
  }
  console.log(`CX5 ${name} ${width}: footer height=${(await footer.boundingBox())!.height}`)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX5-${name}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`CX5 合计精度、底栏过滤、消息避让、报价单子表与引用窗 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await page.setViewportSize({ width, height: 1000 })
    let revision = 0
    await page.route('**/api/me/notifications?*', (route) =>
      route.fulfill({
        json: {
          approval: [],
          workflow: revision
            ? [
                {
                  key: `cx5:${revision}`,
                  category: 'workflow',
                  title: 'CX5 新消息',
                  summary: '底栏仍可操作',
                  time: new Date().toISOString(),
                  unread: true,
                  tone: 'success',
                },
              ]
            : [],
          job: [],
          unread: { approval: 0, workflow: revision ? 1 : 0, job: 0 },
        },
      }),
    )
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await menu(page, 'q4_test_fields')
    const model = (await (await page.request.get('/api/meta/q4_test_fields')).json()) as Model
    expect(model.fields.find((f) => f.key === 'amount')?.coltype).toBe('NUMBER(12,2)')
    const subtotal = page.getByTestId('list-subtotal')
    await expect(subtotal).toContainText('数量 5')
    await expect(subtotal).toContainText('金额 14.64')
    await expect(subtotal).toContainText('评分 140')
    const footer = page.locator('.data-page-base .list-footer')
    // Page navigation sits in the row under the query toolbar (.list-pager); the footer keeps the summary.
    await expect(
      page.locator('.data-page-base .list-pager').getByTestId('page-range'),
    ).toContainText('第 1–2 条，共 2 条')
    await expect(footer.getByTestId('current-filter')).toHaveText('全部记录')
    await capture(page, 'demo-page-total', width, footer)
    await expect(subtotal.getByRole('button', { name: '计算总合计', exact: true })).toHaveCount(0)
    await expect(page.getByTestId('full-subtotal')).toContainText('金额 14.64')
    await capture(page, 'demo-full-total', width, footer)
    revision = 1
    await page.evaluate(() => window.dispatchEvent(new Event('xhsky-workflow-changed')))
    const card = page.locator('.notification-card')
    await expect(card).toBeVisible()
    const cardBox = (await card.boundingBox())!
    const footerBox = (await footer.boundingBox())!
    expect(cardBox.y + cardBox.height).toBeLessThanOrEqual(footerBox.y)
    expect(cardBox.y + cardBox.height).toBeLessThanOrEqual((await subtotal.boundingBox())!.y)
    await capture(page, 'notification-clearance', width, footer)
    revision = 2
    const panelFeed = page.waitForResponse((response) =>
      response.url().includes('/api/me/notifications?'),
    )
    await page.getByRole('button', { name: '消息 1 条未读', exact: true }).click()
    await panelFeed
    await expect(page.locator('.notification-panel')).toBeVisible()
    await expect(card).toHaveCount(0)
    await page.getByRole('button', { name: '消息 1 条未读', exact: true }).click()
    // Query summary is based on the applied condition, and the clear button restores all rows.
    const query = page.locator('.query-card')
    const toggle = query.locator('.query-toggle')
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    const name = query.getByRole('textbox', { name: '名称', exact: true })
    await name.fill('字段甲')
    await name.press('Enter')
    await expect(footer.getByTestId('current-filter')).toContainText('字段甲')
    await expect(footer.locator('.filter-summary')).toBeVisible()
    await capture(page, 'filtered-list', width, footer)
    await footer.getByRole('button', { name: '清除过滤', exact: true }).click()
    await expect(footer.getByTestId('current-filter')).toHaveText('全部记录')
    // Compact DataTable keeps paging below and quick search in the upper toolbar.
    await menu(page, 'crm_quote')
    await page.getByRole('button', { name: `打开记录 ${crmRows().quote}`, exact: true }).click()
    const object = page.locator('.record-modal:visible')
    await object.getByRole('tab', { name: /^报价行/ }).click()
    const childFooter = object.locator('.child-card-inline .list-footer')
    const quick = object.locator('.child-card-inline .template-toolbar .child-quick-search')
    await expect(quick).toBeVisible()
    await expect(childFooter.getByRole('form', { name: '子表查找' })).toHaveCount(0)
    await expect(
      object.locator('.child-card-inline .list-pager').getByRole('combobox', { name: '每页行数' }),
    ).toHaveValue('10')
    if (width === 1440) {
      // The quick search is one small-size control row high (24px). The modal's zoom transition
      // uses an overshoot easing that scales its content slightly above 1 (I4a measured
      // 24.0168), so wait for it to end and allow a sub-pixel remainder.
      await expect(object).not.toHaveClass(/zoom-modal-(?:enter|appear)-active/)
      expect((await quick.boundingBox())!.height).toBeLessThanOrEqual(24.5)
    }
    await capture(page, 'quote-child', width, childFooter)
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    // ReferencePicker has independent compact pagination and selected-record summary.
    await menu(page, 'sys_table')
    const tableQuery = page.locator('.query-card')
    const tableToggle = tableQuery.locator('.query-toggle')
    if ((await tableToggle.getAttribute('aria-expanded')) !== 'true') await tableToggle.click()
    await tableQuery.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
    const picker = page.locator('.reference-modal:visible')
    await expect(picker.getByRole('button', { name: '刷新', exact: true })).toBeVisible()
    await expect(picker.locator('.reference-summary')).toContainText('当前过滤设置')
    await capture(page, 'reference-picker', width, picker.locator('.reference-footer'))
    await picker.getByRole('button', { name: '取消', exact: true }).click()
  })
}
