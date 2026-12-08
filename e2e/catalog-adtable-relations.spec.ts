import { dismissNotifications } from './screenshot'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function shot(page: Page, scene: string, width: number) {
  await dismissNotifications(page)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX2-5-${scene}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`CX2-5 现有表结构状态与关联显示字段 ${width}`, async ({ page }) => {
    test.setTimeout(150000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    const parentID = width === 1440 ? 10010 : 10003
    const parentQuery = `?parent_table=sys_table&parent_id=${parentID}`
    const initial = await page.request.get('/api/data/sys_tablesql' + parentQuery)
    expect(initial.ok()).toBe(true)
    expect((await initial.json()).total).toBe(0)
    await page.getByRole('button', { name: '系统管理', exact: true }).first().click()
    await revealMenu(page, 'sys_table')
    await page.locator('aside [data-table="sys_table"]').last().click()
    const query = page.locator('.query-card')
    const toggle = query.locator('.query-toggle')
    await expect(toggle).toBeVisible()
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    await query
      .getByRole('textbox', { name: '名称', exact: true })
      .fill(width === 1440 ? 'SYS_TABLE' : 'SYS_COLUMN')
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page.getByRole('button', { name: `打开记录 ${parentID}`, exact: true }).click()
    const object = page.locator('.record-modal:visible')
    await object.locator('.object-sections').getByRole('tab', { name: /表SQL/ }).click()
    const form = object.locator('.table-sql-child:visible')
    await expect(form).toHaveAttribute('aria-busy', 'false')
    await expect(form).toContainText('已与定义一致')
    await expect(form.getByRole('button', { name: /执行.*语句/ })).toHaveCount(0)
    await expect(form.locator('.list-grid')).toHaveCount(0)
    await shot(page, 'in-sync', width)
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await expect(object).toBeHidden()
    // Both widths inspect the SYS_TABLE definition's relation rows and edit panel.
    await query.getByRole('textbox', { name: '名称', exact: true }).fill('SYS_TABLE')
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
    await object
      .locator('.object-sections')
      .getByRole('tab', { name: /^关联表/ })
      .click()
    const child = object.locator('.child-card:visible')
    const grid = child.locator('.list-grid')
    for (const [key, value] of [
      ['link_38fa3b58414644c0', '表SQL'],
      ['link_75909949309ce0e8', '元数据层'],
    ]) {
      await expect
        .poll(async () => {
          const cell = grid.locator(`.ag-row[row-id="3"] .ag-cell[col-id="${key}"]`)
          if (await cell.count()) return cell.textContent()
          await grid.locator('.ag-body-horizontal-scroll-viewport').evaluate((el) => {
            el.scrollLeft += 200
          })
          return ''
        })
        .toBe(value)
      await grid.locator(`.ag-row[row-id="3"] .ag-cell[col-id="${key}"]`).scrollIntoViewIfNeeded()
      if (width === 390 && key === 'link_38fa3b58414644c0') {
        // Native scrollIntoView cannot account for AG Grid's pinned columns.
        await expect
          .poll(async () => {
            const cell = await grid
              .locator(`.ag-row[row-id="3"] .ag-cell[col-id="${key}"]`)
              .boundingBox()
            const pinned = await grid
              .locator('.ag-row[row-id="3"] .ag-cell[col-id="open"]')
              .boundingBox()
            if (!cell || !pinned) return false
            const delta = cell.x - (pinned.x + pinned.width + 4)
            if (Math.abs(delta) > 1) {
              await grid.locator('.ag-body-horizontal-scroll-viewport').evaluate((el, x) => {
                el.scrollLeft += x
              }, delta)
              return false
            }
            return cell.x + cell.width <= width - 8
          })
          .toBe(true)
        await shot(page, 'relation-name', width)
      }
    }
    await shot(page, 'relations', width)
    await child.getByRole('button', { name: '编辑行 3', exact: true }).click()
    const editor = child.locator('.new-row-form')
    await expect(editor.locator('[data-field-key="link_38fa3b58414644c0"]')).toContainText('表SQL')
    await expect(editor.locator('[data-field-key="link_75909949309ce0e8"]')).toContainText(
      '元数据层',
    )
    await editor
      .locator('[data-field-key="link_75909949309ce0e8"]')
      .evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot(page, 'relation-edit', width)
    await expect(editor.locator('[data-field-key="virtual_22639"]')).toHaveAttribute(
      'aria-hidden',
      'true',
    )
    await editor.getByRole('button', { name: '关联表选择引用', exact: true }).click()
    const picker = page
      .locator('.arco-modal:visible')
      .filter({ has: page.locator('.reference-picker') })
    const more = picker.getByRole('button', { name: '更多条件 ▾', exact: true })
    if (await more.count()) await more.click()
    await picker.getByRole('textbox', { name: '名称', exact: true }).fill('SYS_TABLESQL')
    await picker.getByRole('button', { name: '查找', exact: true }).click()
    await expect(picker.getByRole('cell', { name: '表SQL', exact: true })).toBeVisible()
    await shot(page, 'reference-picker', width)
    await picker.getByRole('cell', { name: '表SQL', exact: true }).click()
    await expect(editor.getByRole('combobox', { name: '关联表', exact: true })).toHaveValue(
      'SYS_TABLESQL',
    )
    await expect(
      editor.getByRole('combobox', { name: '字段(关联到主表PK)', exact: true }),
    ).toHaveValue('SYS_TABLESQL.SYS_TABLE_ID')
    await editor.getByRole('button', { name: '跳转关联表', exact: true }).click()
    await expect(object.locator('.object-fields-area [data-field-key="name"]')).toContainText(
      'SYS_TABLESQL',
    )
    expect(errors).toEqual([])
  })
}
