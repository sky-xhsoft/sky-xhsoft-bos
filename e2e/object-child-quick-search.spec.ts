import { crmRows } from './crm-fixture'
import { expectDetailToolbar } from './detail-toolbar'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function checkSearch(
  page: Page,
  child: Locator,
  field: string,
  missing: string,
  table: string,
  width: number,
  mode: string,
) {
  const toolbar = child.locator('.template-toolbar')
  const quick = toolbar.getByRole('form', { name: '子表查找' })
  const footer = child.locator('.list-footer')
  await expect(quick).toBeVisible()
  await expectDetailToolbar(child, width)
  await expect(quick).toContainText('条件')
  await expect(quick).toContainText('满足')
  await expect(toolbar.getByRole('button', { name: '查找', exact: true })).toHaveCount(1)
  await expect(footer.locator('.child-quick-search')).toHaveCount(0)
  expect(
    await quick.evaluate((el) => el.parentElement?.classList.contains('toolbar-query-actions')),
  ).toBe(true)
  expect(await quick.evaluate((el) => el.nextElementSibling?.textContent?.trim())).toBe('配置')
  await quick.locator('.arco-select').click()
  await page
    .locator('.arco-select-option:visible')
    .filter({ hasText: new RegExp(`^${field}$`) })
    .click()
  const edit = toolbar.getByRole('switch', { name: '编辑模式', exact: true })
  await expect(edit).toBeChecked()
  await edit.click()
  await expect(edit).not.toBeChecked()
  await edit.click()
  await expect(edit).toBeChecked()
  const value = quick.getByRole('textbox', { name: '查找值' })
  await value.fill(missing)
  const filtered = page.waitForResponse(
    (r) => r.url().includes(`/api/data/${table}?`) && r.request().method() === 'GET',
  )
  await quick.getByRole('button', { name: '查找', exact: true }).click()
  expect((await (await filtered).json()).total).toBe(0)
  await expect(child.locator('.list-pager').getByTestId('page-range')).toContainText(
    '第 0–0 条，共 0 条',
  )
  await value.fill('')
  const restored = page.waitForResponse(
    (r) => r.url().includes(`/api/data/${table}?`) && r.request().method() === 'GET',
  )
  await value.press('Enter')
  expect((await (await restored).json()).total).toBe(1)
  await expect(child.locator('.list-grid .ag-row')).toHaveCount(1)
  await expect(child.locator('.list-pager').getByTestId('page-range')).toContainText(
    '第 1–1 条，共 1 条',
  )
  await child.scrollIntoViewIfNeeded()
  await expect(toolbar).toBeInViewport({ ratio: 1 })
  await expect(footer).toBeInViewport({ ratio: 1 })
  expect((await quick.boundingBox())!.y + (await quick.boundingBox())!.height).toBeLessThanOrEqual(
    (await child.locator('.list-grid').boundingBox())!.y,
  )
  for (const area of [toolbar, quick, footer]) {
    expect(await area.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    const box = (await area.boundingBox())!
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(width)
  }
  // The footer should fit its controls and legends without reserving a removed query row.
  // Legend groups can occupy multiple rows, so measure unused space instead of fixing a height.
  const footprint = await footer.evaluate((el) => {
    const boxes = [...el.querySelectorAll('.footer-summary > *, .page-navigation, .list-legend')]
      .map((node) => node.getBoundingClientRect())
      .filter((box) => box.width > 0 && box.height > 0)
    const contentHeight =
      Math.max(...boxes.map((box) => box.bottom)) - Math.min(...boxes.map((box) => box.top))
    const style = getComputedStyle(el)
    const frame = [
      style.paddingTop,
      style.paddingBottom,
      style.borderTopWidth,
      style.borderBottomWidth,
    ].reduce((sum, value) => sum + parseFloat(value), 0)
    const height = el.getBoundingClientRect().height
    return { height, unused: height - contentHeight - frame }
  })
  expect(Math.abs(footprint.unused)).toBeLessThanOrEqual(1)
  console.log(`CX8 ${mode} ${width}: footer=${footprint.height}, unused=${footprint.unused}`)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await expect(page.locator('.arco-message:visible, .notification-card:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX8-${mode}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`CX8 上方唯一查找、内嵌与独立页签、筛选与恢复 ${width}`, async ({ page }) => {
    test.setTimeout(90000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const records = crmRows()
    for (const [table, id, tab, child, field, missing, mode] of [
      ['crm_quote', records.quote, '报价行', 'crm_quote_line', '行号', '=99999', 'inline'],
      [
        'crm_account',
        records.account,
        '联系人',
        'crm_contact',
        '姓名',
        'CX8-NO-SUCH-CONTACT',
        'standalone',
      ],
    ] as const) {
      await revealMenu(page, table)
      await page.locator(`aside [data-table="${table}"]`).last().click()
      await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
      const object = page.locator('.record-modal:visible')
      await object.getByRole('tab', { name: new RegExp(tab) }).click()
      await checkSearch(
        page,
        object.locator(`.child-card-${mode}`),
        field,
        missing,
        child,
        width,
        mode,
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(object).toBeHidden()
    }
  })
}
