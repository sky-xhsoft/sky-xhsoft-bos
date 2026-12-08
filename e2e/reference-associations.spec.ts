import { publishMetadata, publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
function sql(query: string) {
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
  // Same isolation rule as scripts/e2e.sh: only the disposable E2E database may be written.
  if (
    !/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(parsed.pathname) ||
    decodeURIComponent(parsed.username) !== 'xhsky_owner'
  )
    throw new Error('Isolated xhsky_e2e* database required')
  const result = execFileSync('psql', ['-X', '-qAt', '-v', 'ON_ERROR_STOP=1', '-c', query], {
    env: {
      ...process.env,
      PGDATABASE: parsed.pathname.slice(1),
      PGHOST: parsed.hostname,
      PGPORT: parsed.port || '5432',
      PGUSER: 'xhsky_owner',
      PGPASSWORD: decodeURIComponent(parsed.password),
    },
    encoding: 'utf8',
  }).trim()
  publishSQLConfiguration(query)
  return result
}
async function shot(page: Page, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBe(0)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/W-${name}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390])
  test(`W 大于500条件、多值关联保存与对象日志 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const csrf = (await (await page.request.get('/api/me')).json()).csrf
    const headers = { 'X-XHSKY-CSRF': csrf }
    const prefix = `W502-${width}-${Date.now()}-`
    const old = sql("select coalesce(displaytype,'') from sys_column where id=23984")
    const targets = sql(
      `insert into sys_subsystem(name,isactive) select '${prefix}'||n,'Y' from generate_series(1,502) n returning id`,
    )
      .split('\n')
      .map(Number)
    let owner = 0
    try {
      const configured = await page.request.patch('/api/data/sys_column/23984', {
        headers,
        data: { displaytype: 'popup-multi' },
      })
      expect(configured.status()).toBe(200)
      await publishMetadata(page)
      const created = await page.request.post('/api/data/sys_tablecategory', {
        headers,
        data: { name: prefix + 'owner', sys_subsystem_id: { ids: [targets[0]] } },
      })
      expect(created.status()).toBe(201)
      owner = (await created.json()).id
      await revealMenu(page, 'sys_tablecategory')
      await page.locator('aside [data-table="sys_tablecategory"]').last().click()
      const query = page
        .locator('.query-field')
        .filter({ has: page.locator(':scope > span').filter({ hasText: /^名称$/ }) })
      await query.locator('input').fill(prefix + 'owner')
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await page.getByRole('button', { name: `打开记录 ${owner}`, exact: true }).click()
      const object = page.locator('.object-modal')
      await object.locator('[data-field-key="sys_subsystem_id"] .selection-tags').click()
      const picker = page.locator('.reference-modal')
      await picker
        .locator('.reference-conditions .reference-condition')
        .filter({ hasText: /^名称：/ })
        .locator('input')
        .fill(prefix)
      await picker
        .locator('.reference-toolbar')
        .getByRole('button', { name: '查找', exact: true })
        .click()
      await expect(picker.locator('.arco-pagination-total')).toContainText('502')
      await picker
        .getByRole('button', { name: /^反转条件/ })
        .first()
        .click()
      await expect(picker.locator('.reference-results .reference-excluded')).toHaveCount(1)
      await picker.getByRole('button', { name: '添加全部', exact: true }).click()
      await expect(picker.locator('.reference-condition-summary')).toContainText('502 项')
      await expect(picker.locator('.reference-footer')).toContainText('包含 502 项 · 排除 0 项')
      await expect(picker.locator('tbody .arco-checkbox-checked')).toHaveCount(10)
      await expect(picker.locator('.reference-results .reference-excluded')).toHaveCount(0)
      await expect(picker.getByRole('button', { name: /^反转条件/ }).first()).toHaveText('包含')
      await shot(page, 'ctl-06-condition', width)
      await picker.getByRole('button', { name: '确定', exact: true }).click()
      await expect(object.locator('.selection-condition')).toContainText('条件：')
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect(
        object.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
      ).not.toHaveClass(/loading/)
      await expect
        .poll(async () => {
          const value = await (
            await page.request.get(`/api/data/sys_tablecategory/${owner}`)
          ).json()
          return value.sys_subsystem_id.ids.length
        })
        .toBe(502)
      await expect(object.locator('.selection-count')).toBeVisible()
      const tags = object.locator('.selection-tags')
      expect(await tags.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
      await shot(page, 'object-multi-saved', width)
      await object.getByRole('tab', { name: '操作日志', exact: true }).click()
      await expect(object.locator('.object-logs tbody tr')).toHaveCount(2)
      await expect(object.locator('.object-logs tbody tr').first().locator('td').last()).toHaveText(
        '修改',
      )
      await expect(object.locator('.object-logs tbody tr').last().locator('td').last()).toHaveText(
        '新增',
      )
      await shot(page, 'object-log', width)
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
    } finally {
      if (owner) {
        const deleted = await page.request.delete(`/api/data/sys_tablecategory/${owner}`, {
          headers,
        })
        expect(deleted.status()).toBe(200)
      }
      const restored = await page.request.patch('/api/data/sys_column/23984', {
        headers,
        data: { displaytype: old || null },
      })
      expect(restored.status()).toBe(200)
      sql(`delete from sys_subsystem where name like '${prefix}%'`)
    }
  })
