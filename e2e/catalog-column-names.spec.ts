import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

const verify = process.env.VERIFY_DIR!
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function capture(page: Page, scene: string, width: number) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({ path: `${verify}/CX7-${scene}-${width}.png`, animations: 'disabled' })
}

async function login(page: Page, width: number) {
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
  return errors
}

for (const width of [1440, 390]) {
  test(`CX7 字段名称列表与只读对象 ${width}`, async ({ page }) => {
    const errors = await login(page, width)

    await menu(page, 'sys_column')
    const query = page.locator('.query-card')
    const toggle = query.locator('.query-toggle')
    await expect(toggle).toBeVisible()
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    const more = query.getByRole('button', { name: '更多条件 ▾', exact: true })
    if (await more.count()) await more.click()
    const byName = query.getByRole('textbox', { name: '名称', exact: true })
    await byName.fill('CRM_CONTACT.NAME')
    await byName.press('Enter')
    const grid = page.locator('.list-grid')
    // The original field list has many columns. Scroll the real grid until its
    // NAME column is rendered, including at the 390px viewport.
    await expect
      .poll(async () => {
        const cell = grid.locator('.ag-cell[col-id="name"]').first()
        if (await cell.count()) return cell.textContent()
        await grid.locator('.ag-body-horizontal-scroll-viewport').evaluate((el) => {
          el.scrollLeft += 250
        })
        return ''
      })
      .toBe('CRM_CONTACT.NAME')
    await grid.locator('.ag-cell[col-id="name"]').first().scrollIntoViewIfNeeded()
    await capture(page, 'list', width)
    const metadata = await (await page.request.get('/api/meta/crm_contact')).json()
    const field = metadata.fields.find((f: { key: string }) => f.key === 'name')
    await page.getByRole('button', { name: `打开记录 ${field.id}`, exact: true }).click()
    const object = page.locator('.object-modal:visible')
    const name = object.locator('[data-field-key="name"]')
    await name.scrollIntoViewIfNeeded()
    await expect(name).toContainText('只读')
    await expect(name.locator('.field-readonly')).toHaveText('CRM_CONTACT.NAME')
    await expect(name.locator('input,textarea')).toHaveCount(0)
    await capture(page, 'object', width)
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()

    expect(errors).toEqual([])
  })

  test(`CX7 字段查找与引用回载 ${width}`, async ({ page }) => {
    const errors = await login(page, width)
    const metadata = await (await page.request.get('/api/meta/crm_contact')).json()
    const field = metadata.fields.find((f: { key: string }) => f.key === 'name')
    const object = page.locator('.object-modal:visible')
    await menu(page, 'sys_columnsgrade')
    await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
    const table = object.getByRole('combobox', { name: '表', exact: true })
    // CRM package forms are registered with lower-case table names (the AK is the name).
    await table.fill('crm_contact')
    await table.press('Enter')
    await expect(table).toHaveValue('crm_contact')
    await object.getByRole('button', { name: '字段选择引用', exact: true }).click()
    const picker = page.locator('.arco-modal:visible').last()
    await expect(picker.locator('.reference-picker')).toBeVisible()
    await picker.getByRole('textbox', { name: /查找名称/ }).fill('CRM_CONTACT.NAME')
    await picker.getByRole('button', { name: '查找', exact: true }).click()
    const choice = picker.getByRole('cell', {
      name: `CRM_CONTACT.NAME · ${field.label}`,
      exact: true,
    })
    await expect(choice).toBeVisible()
    // The result grid can re-render once; hover re-resolves the cell and scrolls it into view.
    await choice.hover()
    await capture(page, 'picker', width)
    await choice.click()
    const reference = object.getByRole('combobox', { name: '字段', exact: true })
    await expect(reference).toHaveValue('CRM_CONTACT.NAME')
    await capture(page, 'reference', width)
    // Resolving typed AK uses the same derived value as selecting from the window.
    await reference.fill('CRM_CONTACT.MOBILE')
    await reference.press('Enter')
    await expect(reference).toHaveValue('CRM_CONTACT.MOBILE')
    await expect(reference).toHaveAttribute(
      'title',
      metadata.fields.find((f: { key: string }) => f.key === 'mobile').label,
    )
    const refs = await (
      await page.request.get('/api/references/10003?ak=CRM_CONTACT.MOBILE')
    ).json()
    expect(refs).toHaveLength(1)
    expect(refs[0].ak).toBe('CRM_CONTACT.MOBILE')
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    // Existing records carry both _ak and _label; reopening must retain NAME.
    const saved = await (await page.request.get('/api/data/sys_columnsgrade?page_size=1')).json()
    expect(saved.rows).toHaveLength(1)
    const row = saved.rows[0]
    expect(row.sys_column_id_ak).toMatch(/^[A-Z_0-9]+\./)
    await page.getByRole('button', { name: `打开记录 ${row.id}`, exact: true }).click()
    const restored = object.locator('[data-field-key="sys_column_id"]')
    await restored.scrollIntoViewIfNeeded()
    await expect(restored).toContainText(row.sys_column_id_ak)
    await capture(page, 'reference-reload', width)
    expect(errors).toEqual([])
  })
}
