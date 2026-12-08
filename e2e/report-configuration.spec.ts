import { publishConfigurationChange } from './meta-publish'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
}
async function api(page: Page, path: string, method = 'GET', body?: unknown) {
  const result = await page.evaluate(
    async ({ path, method, body }) => {
      const me = await fetch('/api/me').then((r) => r.json())
      const response = await fetch('/api' + path, {
        method,
        headers: { 'Content-Type': 'application/json', 'X-XHSKY-CSRF': me.csrf },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
      const data = await response.json()
      if (!response.ok) throw new Error(`${path}: ${response.status} ${JSON.stringify(data)}`)
      return data
    },
    { path, method, body },
  )
  await publishConfigurationChange(page, path, method)
  return result
}
async function openMenu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

for (const width of [1440, 390]) {
  test(`BA 四入口和模板设计器闭环 ${width}`, async ({ page }) => {
    const warnings: string[] = []
    page.on('console', (message) => {
      if (message.type() === 'warning' && message.text().includes('[Vue warn]'))
        warnings.push(message.text())
    })
    await page.setViewportSize({ width, height: 1000 })
    await login(page)
    const menu = await api(page, '/menu')
    for (const table of [
      're_v_cxtab_category',
      're_v_cxtab',
      're_cxtab_dimension',
      're_cxtab_fact',
    ]) {
      expect(menu.some((item: { table: string }) => item.table === table)).toBe(true)
    }
    const suffix = `${width}-${Date.now()}`
    const category = await api(page, '/data/re_v_cxtab_category', 'POST', {
      name: `BA类别${suffix}`,
    })
    const queues = await api(page, '/data/sys_processqueue')
    const template = await api(page, '/data/re_v_cxtab', 'POST', {
      name: `BA模板${suffix}`,
      re_cxtab_category_id: category.id,
      sys_table_id: 10010,
      sys_processqueue_id: queues.rows[0].id,
    })
    try {
      await openMenu(page, 're_v_cxtab')
      await page.getByRole('button', { name: `打开记录 ${template.id}`, exact: true }).click()
      const object = page.locator('.object-modal')
      await expect(
        object.getByRole('button', { name: '定义维度和度量', exact: true }),
      ).toBeVisible()
      await object.getByRole('button', { name: '定义维度和度量', exact: true }).click()
      const dialog = page.locator('.ba-definition-dialog')
      await expect(dialog).toContainText('事实表 SYS_TABLE')
      // Fields are picked in the tree; the add bar then puts the selected field into a zone or the measures.
      await dialog.getByRole('button', { name: /^名称\s+name$/ }).click()
      await dialog.getByRole('button', { name: '行', exact: true }).click()
      await dialog.getByRole('button', { name: /^序号\s+orderno$/ }).click()
      await dialog.getByRole('button', { name: '汇总', exact: true }).click()
      const measures = page.locator('.ba-measure-dialog')
      await dialog.getByRole('button', { name: '汇总字段设置', exact: true }).click()
      const description = measures.locator('[aria-label="度量描述 1"] input')
      await description.fill('序号合计')
      await measures.getByRole('button', { name: '确定', exact: true }).click()
      const verify = process.env.VERIFY_DIR!
      mkdirSync(verify, { recursive: true })
      await dialog.screenshot({
        path: join(verify, `BA-definition-${width}.png`),
      })
      await dialog.getByRole('button', { name: '保存交叉表定义', exact: true }).click()
      await expect(dialog).toHaveCount(0)
      let definition = await api(page, `/e/config/templates/${template.id}/definition`)
      expect(definition.dimensions[0].columnlink).toBe('SYS_TABLE.NAME')
      expect(definition.facts[0].function_).toBe('SUM')
      expect(definition.facts[0].description).toBe('序号合计')
      // Definition edits are independent of the generic object's dirty state and require discard confirmation.
      await object.getByRole('button', { name: '定义维度和度量', exact: true }).click()
      await dialog.getByRole('button', { name: '汇总字段设置', exact: true }).click()
      await description.fill('不应保存')
      await measures.getByRole('button', { name: '确定', exact: true }).click()
      await dialog.getByRole('button', { name: '取消', exact: true }).click()
      await page.getByRole('button', { name: '放弃修改', exact: true }).click()
      await expect(dialog).toHaveCount(0)
      definition = await api(page, `/e/config/templates/${template.id}/definition`)
      expect(definition.facts[0].description).toBe('序号合计')
      await object.getByRole('button', { name: '关闭', exact: true }).last().click()
      // Each original maintenance entry remains generic and shows its permitted fields.
      await openMenu(page, 're_cxtab_dimension')
      await expect(page.getByRole('heading', { name: '维度定义', exact: true })).toBeVisible()
      await expect(
        page.locator('.template-toolbar').getByRole('button', { name: '＋ 新增', exact: true }),
      ).toBeVisible()
      const dimensions = await api(page, '/data/re_cxtab_dimension')
      const dim = dimensions.rows.find(
        (row: { re_cxtab_id: number }) => Number(row.re_cxtab_id) === template.id,
      )
      expect(dim).toBeTruthy()
      await page.getByRole('button', { name: `打开记录 ${dim.id}`, exact: true }).click()
      await expect(page.locator('.object-modal')).toContainText('SYS_TABLE.NAME')
      await page
        .locator('.object-modal')
        .getByRole('button', { name: '关闭', exact: true })
        .last()
        .click()
      await openMenu(page, 're_cxtab_fact')
      await expect(page.getByRole('heading', { name: '度量定义', exact: true })).toBeVisible()
      await openMenu(page, 're_v_cxtab_category')
      await page.getByRole('button', { name: `打开记录 ${category.id}`, exact: true }).click()
      await page
        .locator('.object-modal')
        .getByRole('textbox', { name: '中文描述', exact: true })
        .fill('BA浏览器维护')
      await expect(
        page.locator('.object-modal').getByRole('tab', { name: /报表模板/ }),
      ).toHaveCount(0)
      const saved = page.waitForResponse(
        (response) =>
          response.url().endsWith(`/api/data/re_v_cxtab_category/${category.id}`) &&
          response.request().method() === 'PATCH',
      )
      await page.locator('.object-modal').getByRole('button', { name: '保存', exact: true }).click()
      expect((await saved).ok()).toBe(true)
      expect((await api(page, `/data/re_v_cxtab_category/${category.id}`)).description).toBe(
        'BA浏览器维护',
      )
      await page
        .locator('.object-modal')
        .screenshot({ path: join(verify, `BA-category-${width}.png`) })
    } finally {
      const definition = await api(page, `/e/config/templates/${template.id}/definition`)
      await api(page, `/e/config/templates/${template.id}/definition`, 'PUT', {
        revision: definition.revision,
        dimensions: [],
        facts: [],
      })
      await api(page, `/data/re_v_cxtab/${template.id}`, 'DELETE')
      await api(page, `/data/re_v_cxtab_category/${category.id}`, 'DELETE')
      expect(warnings).toEqual([])
    }
  })
}
