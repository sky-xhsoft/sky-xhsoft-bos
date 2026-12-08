import { publishSQLConfiguration } from './meta-publish'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
import { execFileSync } from 'node:child_process'

function sql(statement: string) {
  const result = execFileSync(
    'psql',
    [process.env.E2E_DATABASE_URL!, '-X', '-v', 'ON_ERROR_STOP=1', '-Atc', statement],
    { encoding: 'utf8' },
  ).trim()
  publishSQLConfiguration(statement)
  return result
}
async function statusColumn(page: Page) {
  const scroll = page.locator('.ag-body-horizontal-scroll-viewport').first()
  const header = page.locator('.ag-header-cell[col-id="status"]')
  const max = await scroll.evaluate((el) => el.scrollWidth - el.clientWidth)
  for (let left = 0; left <= max + 300; left += 200) {
    await scroll.evaluate((el, left) => {
      el.scrollLeft = Math.min(left, el.scrollWidth - el.clientWidth)
    }, left)
    await page.waitForTimeout(80)
    if (await header.isVisible()) {
      const box = await header.boundingBox()
      const pinned = await page.locator('.ag-header-cell[col-id="open"]').boundingBox()
      if (box && pinned) {
        await scroll.evaluate(
          (el, delta) => {
            el.scrollLeft += delta
          },
          box.x - pinned.x - pinned.width,
        )
      }
      return
    }
  }
  await expect(header).toBeVisible()
}

async function menu(page: Page, table: string) {
  const close = page.getByRole('button', { name: '关闭菜单', exact: true })
  if (await close.isVisible()) await close.click()
  const module = page.getByRole('button', { name: '系统管理', exact: true }).first()
  if (!(await module.evaluate((el) => el.classList.contains('active')))) await module.click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
for (const width of [1440, 390]) {
  test(`CX2-3 字典样式与分组图例 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    // Isolated visual fixtures cover all three states, then are removed in finally.
    const ids =
      sql(`insert into q4_test_fields(name,status,au_state,sys_client_id,sys_org_id,isactive)
      select 'CX23-${width}-' || s,s,case when s=3 then 'W' when s=2 then 'A' else null end,1,1,'Y'
      from generate_series(1,3) s returning id`)
        .split('\n')
        .filter((v) => /^\d+$/.test(v))
    try {
      await menu(page, 'q4_test_fields')
      await expect(page.locator('.list-grid .ag-row').first()).toBeVisible()
      await statusColumn(page)
      await page.locator('.list-footer').scrollIntoViewIfNeeded()
      if (process.env.CX2_STYLES_BASELINE !== '1') {
        await expect(page.locator('.list-legend')).toContainText('状态：')
        await expect(page.locator('.list-legend')).toContainText('未提交')
        await expect(page.locator('.list-legend')).toContainText('提交')
        await expect(page.locator('.list-legend')).toContainText('待批')
        await expect(page.locator('.list-grid .ag-row.list-row-muted').first()).toBeVisible()
        for (const [tone, label] of [
          ['muted', '未提交'],
          ['success', '提交'],
          ['warning', '待批'],
        ]) {
          await expect(
            page
              .locator(`.ag-cell[col-id="status"] .list-tone-${tone}`)
              .filter({ hasText: label })
              .first(),
          ).toBeVisible()
        }
        await expect(page.locator('.list-legend [data-field="au_state"]')).toHaveCount(0)
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
        true,
      )
      await page.screenshot({
        path: `${process.env.VERIFY_DIR}/CX2-3-${process.env.CX2_STYLES_BASELINE === '1' ? 'before' : 'after'}-${width}.png`,
        animations: 'disabled',
      })
    } finally {
      sql(`delete from q4_test_fields where id in (${ids.join(',')})`)
    }
  })
}
