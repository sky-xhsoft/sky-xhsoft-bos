import { publishSQLConfiguration, publishConfigurationChange } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
function sql(statement: string) {
  const url = new URL(process.env.E2E_DATABASE_URL!)
  if (!/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(url.pathname))
    throw new Error('isolated E2E database required')
  const result = execFileSync(
    'psql',
    [process.env.E2E_DATABASE_URL!, '-X', '-v', 'ON_ERROR_STOP=1', '-Atc', statement],
    { encoding: 'utf8' },
  ).trim()
  publishSQLConfiguration(statement)
  return result
}
async function call(page: Page, path: string, body?: unknown, method = body ? 'PATCH' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
for (const width of [1440, 390]) {
  test(`CX2-4 字段边界夹具 请求原文与当前字段权限 ${width}`, async ({ page }) => {
    test.setTimeout(90000)
    await page.setViewportSize({ width, height: 1000 })
    let releaseEditor!: () => void
    let editorRequested = false
    const editorReady = new Promise<void>((resolve) => (releaseEditor = resolve))
    await page.route(
      (url) => url.pathname.endsWith('/src/components/common/RichtextEditor.vue'),
      async (route) => {
        editorRequested = true
        await editorReady
        await route.continue()
      },
    )
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const closeMenu = page.getByRole('button', { name: '关闭菜单', exact: true })
    if (await closeMenu.isVisible()) await closeMenu.click()
    await page.getByRole('button', { name: '系统管理', exact: true }).first().click()
    const name = `CX2请求日志${width}`
    const created = await call(page, '/data/q4_test_fields', { name }, 'POST')
    const path = `/data/q4_test_fields/${created.id}`
    const oldProps = sql(
      "select coalesce(props,'') from sys_column where sys_table_id=974000 and dbname='SUMMARY'",
    )
    try {
      await revealMenu(page, 'q4_test_fields')
      await page.locator('aside [data-table="q4_test_fields"]').last().click()
      await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
      const modal = page.locator('.record-modal:visible')
      const code = modal.locator('[data-field-key="code"] input')
      // Reproduce slow richtext loading while the user is already editing another field.
      await expect.poll(() => editorRequested).toBe(true)
      await code.focus()
      releaseEditor()
      await expect(modal.locator('.richtext-editor [contenteditable="true"]')).toBeAttached()
      await expect(code).toBeFocused()
      await modal.locator('[data-field-key="name"] input').fill(name + '已改')
      await code.fill('CX2-JSON')
      await modal
        .locator('[data-field-key="summary"]')
        .locator('input,textarea')
        .fill('权限隐藏内容')
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect.poll(async () => (await call(page, path)).code).toBe('CX2-JSON')
      await modal.getByRole('tab', { name: '操作日志', exact: true }).click()
      const logs = modal.locator('.object-logs')
      await logs.getByRole('button', { name: '展开请求原文', exact: true }).first().click()
      const detail = logs.locator('.object-log-request').first()
      await expect(detail.locator('.request-location')).toHaveText(`PATCH /api${path}`)
      const more = detail.getByRole('button', { name: '展开', exact: true })
      if (await more.isVisible()) await more.click()
      await expect(detail.locator('pre')).toContainText('CX2-JSON')
      await expect(detail.locator('pre')).toContainText('权限隐藏内容')
      await expect(detail.locator('pre')).toContainText('"name":')
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
        .toBe(0)
      await expect(
        detail.locator('pre').evaluate((el) => el.scrollWidth <= el.clientWidth),
      ).resolves.toBe(true)
      await detail.locator('.request-location').scrollIntoViewIfNeeded()
      await expect(page.locator('.arco-message:visible')).toHaveCount(0)
      await page.screenshot({
        path: `${process.env.VERIFY_DIR}/CX2-4-request-${width}.png`,
        animations: 'disabled',
      })
      // Revoke after the request was stored: read-time filtering must hide historical values too.
      sql(
        `update sys_column set props='{"sgrade":999}' where sys_table_id=974000 and dbname='SUMMARY'`,
      )
      const history = await call(page, path + '/logs')
      expect(JSON.stringify(history)).not.toContain('权限隐藏内容')
      expect(JSON.stringify(history)).not.toContain('"summary"')
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
      await modal.getByRole('tab', { name: '操作日志', exact: true }).click()
      await logs.getByRole('button', { name: '展开请求原文', exact: true }).first().click()
      if (await more.isVisible()) await more.click()
      await expect(detail.locator('pre')).not.toContainText('summary')
      await expect(detail.locator('pre')).not.toContainText('权限隐藏内容')
      await expect(detail.locator('pre')).toContainText('CX2-JSON')
      await detail.locator('.request-location').scrollIntoViewIfNeeded()
      await expect(page.locator('.arco-message:visible')).toHaveCount(0)
      await page.screenshot({
        path: `${process.env.VERIFY_DIR}/CX2-4-permissions-${width}.png`,
        animations: 'disabled',
      })
    } finally {
      releaseEditor()
      sql(
        `update sys_column set props='${oldProps.replaceAll("'", "''")}' where sys_table_id=974000 and dbname='SUMMARY'`,
      )
      await call(page, path, undefined, 'DELETE')
    }
  })
}
