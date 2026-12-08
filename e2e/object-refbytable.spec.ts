import { test, expect, type Locator } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

/** Open the query area once the list is ready (isVisible() does not wait and could close it). */
async function openQuery(query: Locator) {
  const toggle = query.locator('.query-toggle')
  await expect(toggle).toBeVisible()
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
}

// R5: SYS_REFBYTABLE (关联表) drives object tabs; the 表 record has its own 关联表 tab.
test('R5 表对象页“关联表”页签列出 SYS_REFBYTABLE 行', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await revealMenu(page, 'sys_table')
  await page.locator('aside [data-table="sys_table"]').last().click()
  const query = page.locator('.query-card')
  await openQuery(query)
  const byName = query.getByRole('textbox', { name: '名称', exact: true })
  await byName.fill('SYS_TABLE')
  await byName.press('Enter')
  await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
  const record = page.locator('.record-modal')
  const tabs = record.locator('.object-sections')
  await expect(tabs.getByRole('tab', { name: /^字段 \(\d+\)$/ })).toBeVisible()
  await tabs.getByRole('tab', { name: /^关联表 \(\d+\)$/ }).click()
  const grid = record.locator('.child-card .list-grid')
  // Original columns: SYS_REFBY_TABLE_ID;NAME and SYS_REFBY_COLUMN_ID;NAME show table / field names.
  await expect(grid).toContainText('SYS_COLUMN')
  await expect(grid).toContainText('SYS_REFBYTABLE')
  await expect(grid).toContainText('SYS_TABLE_ID')
  await expect(record.locator('.child-card .ag-header')).toContainText('字段(关联到主表PK)')
})
