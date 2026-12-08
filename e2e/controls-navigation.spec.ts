import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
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
async function capture(page: Page, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBe(0)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${verify}/W-${name}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`W 对象表格式、必填引用清空、错误定位和新增修改 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await login(page)
    await menu(page, 'sys_table')
    await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
    const picker = page.locator('.reference-modal')
    await expect(picker.locator('tbody tr').first()).toBeVisible()
    await picker.getByRole('button', { name: '添加全部', exact: true }).click()
    await expect(picker.locator('.reference-results .arco-checkbox')).not.toHaveCount(0)
    await picker
      .getByRole('button', { name: /^反转条件/ })
      .first()
      .click()
    await expect(picker.locator('.reference-excluded')).toHaveCount(1)
    await expect(picker.locator('.reference-excluded .arco-checkbox-label')).toHaveCSS(
      'color',
      'rgb(245, 63, 63)',
    )
    await capture(page, 'ctl-06-picker', width)
    await picker.getByRole('button', { name: '取消', exact: true }).click()
    await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
    const modal = page.locator('.object-modal')
    const category = modal.locator('[data-field-key="sys_tablecategory_id"]')
    await expect(category.locator('.reference-jump')).toBeVisible()
    const dialogBounds = await modal.boundingBox()
    const footerBounds = await modal.locator('.object-toolbar').boundingBox()
    expect(footerBounds!.y + footerBounds!.height).toBeLessThanOrEqual(
      dialogBounds!.y + dialogBounds!.height,
    )
    await capture(page, '04-object-A', width)
    await category.getByRole('button', { name: '类别选择引用', exact: true }).click()
    await expect(picker.locator('tbody tr').first()).toBeVisible()
    await expect(picker.locator('.reference-footer')).toContainText('已选：元数据层')
    await capture(page, 'ctl-05-picker', width)
    await picker.getByRole('button', { name: '取消', exact: true }).click()
    // Emptying the AK box and leaving it clears the reference.
    await category.getByRole('combobox', { name: '类别', exact: true }).fill('')
    await category.getByRole('combobox', { name: '类别', exact: true }).press('Tab')
    await expect(category.locator('.reference-jump')).toHaveCount(0)
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '保存', exact: true })
      .click()
    await expect(modal.locator('.error-alert')).toContainText('1 个字段需要修改')
    await expect(
      category.locator('input'),
      await page.evaluate(() =>
        JSON.stringify({
          active: document.activeElement?.outerHTML,
          modals: [...document.querySelectorAll<HTMLElement>('.arco-modal')]
            .filter((el) => el.getClientRects().length)
            .map((el) => ({
              title: el.querySelector('.arco-modal-header')?.textContent,
              visible: getComputedStyle(el).visibility,
            })),
        }),
      ),
    ).toBeFocused()
    await expect(category.locator('.field-error')).toContainText('类别为必填项')
    const header = await modal.locator('.arco-modal-header').boundingBox()
    expect(header!.y).toBeGreaterThanOrEqual(0)
    const fieldBounds = await category.locator('input').boundingBox()
    expect(fieldBounds!.y).toBeGreaterThanOrEqual(header!.y + header!.height)
    expect(fieldBounds!.y + fieldBounds!.height).toBeLessThanOrEqual(900)
    await capture(page, 'ctl-05-clear-error', width)
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    await menu(page, 'sys_limitvalue_group')
    await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
    const name = modal.locator('[data-field-key="name"] input')
    await modal.locator('.object-form .arco-collapse-item-header').first().click()
    await expect(name).toBeHidden()
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '保存', exact: true })
      .click()
    await expect(name).toBeFocused()
    const prefix = `W-${width}-${Date.now()}`
    await name.fill(prefix)
    await name.press('Enter')
    await expect(modal.getByRole('heading', { name: '新增字段选项组', exact: true })).toBeVisible()
    await name.press('Control+s')
    await expect(modal.getByRole('heading', { name: '编辑字段选项组', exact: true })).toBeVisible()
    await expect(
      modal.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
    ).not.toHaveClass(/arco-btn-loading/)
    await name.fill(prefix + '-修改')
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '保存', exact: true })
      .click()
    await expect(modal.locator('.object-navigation .dirty-state')).toHaveCount(0)
    await expect(name).toHaveValue(prefix + '-修改')
    await capture(page, 'object-saved', width)
  })
}
test('W 当前列表上一条下一条与脏确认、选项数组查询', async ({ page }) => {
  await login(page)
  await menu(page, 'sys_table')
  await expect(page.locator('.list-grid .ag-row')).toHaveCount(20)
  const ids = await page
    .locator('.list-grid button[aria-label^="打开记录 "]')
    .evaluateAll((els) =>
      els.map((el) => Number(el.getAttribute('aria-label')!.replace('打开记录 ', ''))),
    )
  expect(ids.length).toBe(20)
  await page.getByRole('button', { name: `打开记录 ${ids[0]}`, exact: true }).click()
  const modal = page.locator('.object-modal')
  await expect(modal.getByRole('button', { name: '← 上一条', exact: true })).toBeDisabled()
  await modal.locator('[data-field-key="description"] input').fill('W 未保存')
  await modal.getByRole('button', { name: '下一条 →', exact: true }).click()
  await page.getByRole('button', { name: '继续编辑', exact: true }).click()
  await expect(modal.locator('.object-title .arco-tag')).toHaveText(`# ${ids[0]}`)
  await modal.getByRole('button', { name: '下一条 →', exact: true }).click()
  await page.getByRole('button', { name: '放弃修改', exact: true }).click()
  await expect(modal.locator('.object-title .arco-tag')).toHaveText(`# ${ids[1]}`)
  await modal.getByRole('button', { name: '← 上一条', exact: true }).click()
  await expect(modal.locator('[data-field-key="description"] input')).not.toHaveValue('W 未保存')
  await modal.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await page.getByRole('button', { name: `打开记录 ${ids[19]}`, exact: true }).click()
  const nextPage = page.waitForResponse(
    (response) =>
      response.url().includes('/api/data/sys_table?') &&
      new URL(response.url()).searchParams.get('start') === '20',
  )
  await modal.getByRole('button', { name: '下一条 →', exact: true }).click()
  const second = await (await nextPage).json()
  await expect(modal.locator('.object-title .arco-tag')).toHaveText(`# ${second.rows[0].id}`)
  await modal.getByRole('button', { name: '← 上一条', exact: true }).click()
  await expect(modal.locator('.object-title .arco-tag')).toHaveText(`# ${ids[19]}`)
  await modal.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  const query = page.locator('.query-field').filter({
    has: page.locator(':scope > span').filter({ hasText: /^可用$/ }),
  })
  // Original option condition: single select whose first entry is “--全部--”.
  // Closing the record reloads the list; open the select once that has settled.
  await page.waitForLoadState('networkidle')
  await query.locator('.arco-select-view').click()
  await expect(page.locator('.arco-select-option:visible')).toHaveText(['--全部--', '否', '是'])
  await page.locator('.arco-select-option:visible').filter({ hasText: /^否$/ }).click()
  const onlyInactive = page.waitForResponse(
    (r) => r.url().includes('/api/data/sys_table?') && r.url().includes('filter='),
  )
  await page.getByRole('button', { name: '查找', exact: true }).click()
  const inactive = await (await onlyInactive).json()
  expect(inactive.rows.every((row: { isactive: string }) => row.isactive === 'N')).toBe(true)
  await query.locator('.arco-select-view').click()
  await page
    .locator('.arco-select-option:visible')
    .filter({ hasText: /^--全部--$/ })
    .click()
  const request = page.waitForRequest(
    (r) => r.url().includes('/api/data/sys_table?') && r.url().includes('filter='),
  )
  const both = page.waitForResponse(
    (r) => r.url().includes('/api/data/sys_table?') && r.url().includes('filter='),
  )
  await page.getByRole('button', { name: '查找', exact: true }).click()
  const filter = JSON.parse(new URL((await request).url()).searchParams.get('filter')!)
  expect(filter.isactive ?? null).toBeNull()
  expect((await (await both).json()).total).toBeGreaterThan(inactive.total)
  await capture(page, 'ctl-04-query', 1440)
})
