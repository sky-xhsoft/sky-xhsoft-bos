import { join } from 'node:path'
import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'

// 报表中心 was cancelled (2026-11-14, user): no 报表中心 subsystem in the top bar and the
// built-in report catalog is no longer a menu; configured reports run under 报表分析.
test('报表中心已取消：顶部无报表中心，菜单无内置报表目录', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('button', { name: '系统管理', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '报表中心', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '报表分析', exact: true })).toBeVisible()
  for (const path of [
    '/api/reports/demo',
    '/api/e/reports/catalog',
    '/api/e/reports/2541/manifest',
  ]) {
    expect((await page.request.get(path)).status()).toBe(404)
  }
  const entries = (await (await page.request.get('/api/menu')).json()) as {
    table: string
    module: number
  }[]
  expect(entries.filter((entry) => entry.table.startsWith('e_report_'))).toEqual([])
  expect(entries.filter((entry) => entry.module === 4)).toEqual([])
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await page.screenshot({ path: join(process.env.VERIFY_DIR!, `Q4b4-retired-${width}.png`) })
  }
})
