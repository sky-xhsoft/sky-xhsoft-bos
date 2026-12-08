import { dismissNotifications } from './screenshot'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
import { publishMetadata } from './meta-publish'

async function call(page: Page, path: string, data?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method: data === undefined ? 'GET' : 'PATCH',
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  return response.json()
}
async function menu(page: Page, module: string, table: string) {
  const close = page.getByRole('button', { name: '关闭菜单', exact: true })
  if (await close.isVisible()) await close.click()
  await page.getByRole('button', { name: module, exact: true }).first().click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function shot(page: Page, scene: string, width: number) {
  await dismissNotifications(page)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX2-6-${scene}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`CX2-6 表上选择图例、重新装载后生效 ${width}`, async ({ page }) => {
    test.setTimeout(150000)
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const original = await call(page, '/data/sys_table/974000')
    try {
      // Establish empty=all through the same explicit publication used by other fixtures.
      await call(page, '/data/sys_table/974000', { show_legends: '' })
      await publishMetadata(page)
      await page.reload()
      await menu(page, '系统管理', 'q4_test_fields')
      const legends = page.locator('main .list-legend [data-field]')
      await expect(page.locator('main .list-legend [data-field="priority"]')).toBeVisible()
      await expect(page.locator('main .list-legend [data-field="status"]')).toBeVisible()
      await expect(page.locator('main .list-legend [data-field="au_state"]')).toBeVisible()
      const all = await legends.count()
      expect(all).toBeGreaterThan(2)
      await menu(page, '系统管理', 'sys_table')
      const query = page.locator('.query-card')
      const toggle = query.locator('.query-toggle')
      if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
      await query.getByRole('textbox', { name: '名称', exact: true }).fill('Q4_TEST_FIELDS')
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await page.getByRole('button', { name: '打开记录 974000', exact: true }).click()
      const object = page.locator('.record-modal:visible')
      const field = object.locator('[data-field-key="show_legends"]')
      await field.scrollIntoViewIfNeeded()
      await expect(field).toContainText('重新装载系统结构')
      await field.locator('.arco-select').click()
      const options = page.locator('.arco-select-dropdown:visible')
      await expect(options).toContainText('审核状态（au_state）')
      await expect(options).not.toContainText('颜色（color）')
      await options.getByText('优先级（priority）', { exact: true }).click()
      await object
        .locator('.object-sections')
        .getByRole('tab', { name: '对象信息', exact: true })
        .click()
      await expect(options).toBeHidden()
      await field.scrollIntoViewIfNeeded()
      await shot(page, 'configuration', width)
      const saved = page.waitForResponse(
        (r) => r.url().includes('/api/data/sys_table/974000') && r.request().method() === 'PATCH',
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      expect((await saved).ok()).toBeTruthy()
      await expect(object.locator('.dirty-state')).toHaveCount(0)
      expect((await call(page, '/data/sys_table/974000')).show_legends).toBe('priority')
      expect((await call(page, '/meta/q4_test_fields')).show_legends ?? '').toBe('')
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(object).toBeHidden()
      await menu(page, '系统管理', 'q4_test_fields')
      await expect(legends).toHaveCount(all)
      await publishMetadata(page)
      await page.reload()
      await menu(page, '系统管理', 'q4_test_fields')
      await expect(legends).toHaveCount(1)
      await expect(legends).toHaveAttribute('data-field', 'priority')
      await expect(legends).toContainText('高')
      await expect(legends).toContainText('低')
      // The sample priority is H; its unselected status=1 must not add the muted row tone.
      const row = page.locator('main .ag-row[row-id="974201"]').first()
      await expect(row).toHaveClass(/list-row-danger/)
      await expect(row).not.toHaveClass(/list-row-muted/)
      const model = await call(page, '/meta/q4_test_fields')
      expect(model.option_styles['110104']).toHaveLength(4)
      await shot(page, 'selected-list', width)
      expect(errors).toEqual([])
    } finally {
      await call(page, '/data/sys_table/974000', { show_legends: original.show_legends ?? '' })
      await publishMetadata(page)
    }
  })
}
