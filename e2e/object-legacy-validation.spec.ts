import { publishConfigurationChange } from './meta-publish'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function call(page: Page, path: string, body?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method: body ? 'PATCH' : 'GET',
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, body ? 'POST' : 'GET')
  return response.json()
}

test('CX-4 编辑 SYS_USERS 表只改序号，未改超长备注原样保留', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  const path = '/data/sys_table/10085'
  const old = await call(page, path)
  expect([...old.comments].length).toBe(335)
  const column = await call(page, '/data/sys_column/1470')
  expect(column.coltype).toBe('VARCHAR2(1000)')
  await revealMenu(page, 'sys_table')
  await page.locator('aside [data-table="sys_table"]').last().click()
  await page.getByRole('textbox', { name: '名称', exact: true }).fill('SYS_USERS')
  await page.getByRole('button', { name: '查找', exact: true }).click()
  try {
    // First verify the published fix, then reproduce an unrelated obsolete limit.
    for (const [index, limit] of [1000, 120].entries()) {
      if (limit === 120) await call(page, '/data/sys_column/1470', { coltype: 'VARCHAR2(120)' })
      await page.getByRole('button', { name: '打开记录 10085', exact: true }).click()
      const modal = page.locator('.record-modal:visible')
      await expect(modal.locator('[data-field-key="comments"] textarea')).toHaveValue(old.comments)
      const orderno = Number(old.orderno ?? 0) + index + 1
      await modal.locator('[data-field-key="orderno"] input').fill(String(orderno))
      const saved = page.waitForResponse(
        (response) =>
          response.url().endsWith('/api' + path) && response.request().method() === 'PATCH',
      )
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      const response = await saved
      expect(response.ok(), await response.text()).toBeTruthy()
      expect(response.request().postDataJSON()).toEqual({ orderno })
      await expect(modal.locator('[data-field-key="orderno"] input')).toHaveValue(String(orderno))
      const record = await call(page, path)
      expect(record.orderno).toBe(orderno)
      expect(record.comments).toBe(old.comments)
      await page.screenshot({ path: `${process.env.VERIFY_DIR}/CX4-legacy-limit-${limit}.png` })
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
    }
  } finally {
    await call(page, '/data/sys_column/1470', { coltype: column.coltype })
    await call(page, path, { orderno: old.orderno })
  }
})
