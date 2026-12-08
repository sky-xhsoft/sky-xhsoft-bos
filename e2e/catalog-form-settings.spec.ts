import { dismissNotifications } from './screenshot'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { e2eSQL } from './meta-publish'
import { revealMenu } from './menu'

async function shot(page: Page, scene: string, width: number) {
  await dismissNotifications(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/FCFG-01A-${scene}-${width}.png`,
    animations: 'disabled',
  })
}

// FCFG-01A: a field's "open the owner form's rules" lands on the 表单配置 area.
for (const width of [1440, 390]) {
  test(`FCFG-01A 字段跳转到所属表单的规则与参数 ${width}`, async ({ page }) => {
    test.setTimeout(150000)
    await page.setViewportSize({ width, height: width > 600 ? 1000 : 844 })
    const field = Number(
      e2eSQL(`select id from sys_column where name='CRM_OPPORTUNITY.MANUAL_AMOUNT'`),
    )
    expect(field).toBeGreaterThan(0)
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))

    await page.getByRole('button', { name: '系统管理', exact: true }).first().click()
    await revealMenu(page, 'sys_column')
    await page.locator('aside [data-table="sys_column"]').last().click()
    const query = page.locator('.query-card')
    const toggle = query.locator('.query-toggle')
    await expect(toggle).toBeVisible()
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    await query.getByRole('textbox', { name: '表内名称', exact: true }).fill('MANUAL_AMOUNT')
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page.getByRole('button', { name: `打开记录 ${field}`, exact: true }).click()

    const detail = page.locator('.record-modal:visible').last()
    await expect(detail).toBeVisible()
    const jump = detail.getByRole('button', { name: '打开所属表单的规则与参数', exact: true })
    await jump.scrollIntoViewIfNeeded()
    await jump.click()

    const settings = page.locator('.record-modal:visible').last().locator('section.form-settings')
    await expect(settings.locator('header')).toContainText('crm_opportunity')
    const active = settings.locator('.arco-tabs-tab-active')
    await expect(active).toHaveText('规则与参数')
    await expect(settings.locator('header')).toBeInViewport()
    await expect(active).toBeInViewport()
    await expect(active).toBeFocused()
    await shot(page, 'jump', width)
    expect(errors).toEqual([])
  })
}
