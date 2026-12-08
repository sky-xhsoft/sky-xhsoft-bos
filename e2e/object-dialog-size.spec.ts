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
}
async function openList(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

test('列表默认每页 20 条，明细表仍为 10 条；对象窗口可放大并记住', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  await openList(page, 'sys_table')
  await expect(page.locator('.list-grid .ag-row')).toHaveCount(20)
  await expect(page.getByTestId('page-range').first()).toContainText('第 1–20 条，共 ')

  const ids = await page
    .locator('.list-grid button[aria-label^="打开记录 "]')
    .evaluateAll((els) => els.map((el) => el.getAttribute('aria-label')!.replace('打开记录 ', '')))
  await page.getByRole('button', { name: `打开记录 ${ids[0]}`, exact: true }).click()
  const modal = page.locator('.arco-modal.object-modal')
  await expect(modal).toBeVisible()
  await expect(modal).not.toHaveClass(/zoom-modal-enter-active/)
  const normal = (await modal.boundingBox())!
  // showObject2 width: window - 200.
  expect(Math.round(normal.width)).toBe(1440 - 200)

  await modal.getByRole('button', { name: '放大窗口', exact: true }).click()
  await expect(modal.getByRole('button', { name: '还原窗口', exact: true })).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await expect.poll(async () => Math.round((await modal.boundingBox())!.width)).toBe(1440 - 16)
  const max = (await modal.boundingBox())!
  expect(Math.round(max.height)).toBe(900 - 16)
  expect(max.x).toBe(8)
  expect(max.y).toBe(8)
  // Size stays the same across tabs; the child table keeps its 10-row default.
  await modal.getByRole('tab').nth(1).click()
  await expect(modal.locator('.child-card .list-grid .ag-row').first()).toBeVisible()
  await expect(modal.locator('.child-card').getByTestId('page-range')).toContainText('第 1–')
  expect(await modal.locator('.child-card .list-grid .ag-row').count()).toBeLessThanOrEqual(10)
  expect(Math.round((await modal.boundingBox())!.height)).toBe(Math.round(max.height))
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/MAX-object-max-1440.png`,
    animations: 'disabled',
  })
  await modal.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()

  // The choice is remembered for the next record.
  await page.getByRole('button', { name: `打开记录 ${ids[1]}`, exact: true }).click()
  await expect(modal).toBeVisible()
  await expect.poll(async () => Math.round((await modal.boundingBox())!.width)).toBe(1440 - 16)
  await modal.getByRole('button', { name: '还原窗口', exact: true }).click()
  await expect.poll(async () => Math.round((await modal.boundingBox())!.width)).toBe(1440 - 200)
  expect(Math.round((await modal.boundingBox())!.height)).toBe(Math.round(normal.height))
  await modal.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
})

test('手机宽度对象窗口全屏，不显示放大按钮', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await login(page)
  await openList(page, 'sys_table')
  await page
    .getByRole('button', { name: /^打开记录 / })
    .first()
    .click()
  const modal = page.locator('.arco-modal.object-modal')
  await expect(modal).toBeVisible()
  await expect(modal.getByRole('button', { name: '放大窗口', exact: true })).toBeHidden()
  await expect
    .poll(async () => {
      const box = (await modal.boundingBox())!
      return [Math.round(box.x), Math.round(box.width)]
    })
    .toEqual([0, 390])
})
