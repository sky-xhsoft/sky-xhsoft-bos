import { e2eSQL } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

// Q line: query / loading / lookup behaviour follows the original XH-SKY scripts
// (portalcontrol.js, object_query.js, gridcontrol.js, QueryUtils.toSQLClause).
/** artDialog placement: centred, top = `share` of the free height (object_query top '7%'). */
async function placed(page: Page, dialog: Locator, share: number) {
  await expect
    .poll(async () => {
      const box = (await dialog.boundingBox())!
      const view = page.viewportSize()!
      return [
        Math.abs(box.x - (view.width - box.width) / 2) <= 1,
        Math.abs(box.y - share * Math.max(0, view.height - box.height)) <= 2,
      ]
    })
    .toEqual([true, true])
}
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
async function search(page: Page, label: string, value: string) {
  const box = page.locator('.query-fields').getByRole('textbox', { name: label, exact: true })
  await box.fill(value)
  const done = page.waitForResponse((r) => r.url().includes('/api/data/sys_table?'))
  await box.press('Enter')
  return done
}

test('列表条件按原语法、偏移分页、多选弹窗原交互', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  await openList(page, 'sys_table')
  await expect(page.locator('.query-toggle')).toHaveText(/查询条件 - 表/)
  // Every condition shows; no 查询 / 重置 / 展开条件 buttons of the form's own.
  await expect(page.getByRole('button', { name: '展开条件', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '重置', exact: true })).toHaveCount(0)

  expect((await (await search(page, '名称', '=SYS_TABLE')).json()).total).toBe(1)
  await expect(page.getByTestId('current-filter')).toContainText('(名称 = SYS_TABLE)')
  expect(
    (await (await search(page, '名称', 'SYS_TABLECATEGORY SYS_COLUMNSGRADE')).json()).total,
  ).toBe(2)
  const wildcard = await (await search(page, '名称', 'SYS_TABLE*')).json()
  expect(wildcard.rows.every((r: { name: string }) => r.name.startsWith('SYS_TABLE'))).toBe(true)
  await search(page, '名称', '')

  // 末页 shows the last N rows (start = total - range).
  const resized = page.waitForResponse((r) => r.url().includes('/api/data/sys_table?'))
  await page.getByRole('combobox', { name: '每页行数' }).selectOption('10')
  await resized
  const last = page.waitForResponse((r) => r.url().includes('/api/data/sys_table?'))
  await page.getByRole('button', { name: '末页', exact: true }).click()
  const end = await (await last).json()
  expect(end.start).toBe(end.total - 10)
  await expect(page.getByTestId('page-range')).toContainText(
    `第 ${end.total - 9}–${end.total} 条，共 ${end.total} 条`,
  )
  await expect(page.getByRole('button', { name: '下页', exact: true })).toBeDisabled()

  // Multi-select lookup (toggle_m): window - 400 wide (at least 610), empty 确定 refused, 排除 renames 添加全部.
  await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
  const picker = page.locator('.reference-modal:visible')
  await expect(picker).toBeVisible()
  await expect
    .poll(async () => Math.round((await picker.boundingBox())!.width))
    .toBe(Math.min(900, page.viewportSize()!.width - 24))
  await placed(page, picker, 0.07)
  await picker.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.getByText('没有数据需要处理')).toBeVisible()
  await expect(picker).toBeVisible()
  await picker.locator('.arco-checkbox').filter({ hasText: '排除' }).click()
  await expect(picker.getByRole('button', { name: '排除全部', exact: true })).toBeVisible()
  await picker.locator('.arco-checkbox').filter({ hasText: '排除' }).click()
  await expect(picker.getByRole('button', { name: '添加全部', exact: true })).toBeVisible()
  await expect(picker.getByText('[', { exact: false }).first()).toBeVisible()
  await expect(picker.getByRole('button', { name: '刷新', exact: true })).toBeVisible()

  // Drag across rows checks them (jQuery selectable).
  const rows = picker.locator('.arco-table-body tbody tr.arco-table-tr')
  await expect(rows.nth(2)).toBeVisible()
  const from = (await rows.nth(0).locator('td').nth(2).boundingBox())!
  const to = (await rows.nth(2).locator('td').nth(2).boundingBox())!
  await page.mouse.move(from.x + 5, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(to.x + 5, to.y + to.height / 2, { steps: 6 })
  await page.mouse.up()
  await expect(picker.locator('.reference-selected-list .arco-checkbox')).toHaveCount(3)
  await expect(picker.locator('.reference-summary')).toContainText('* 多选结果: 包含(')

  // Double-click opens the record (oq.mo) without closing the lookup.
  await rows.nth(0).locator('td').nth(2).dblclick()
  const object = page.locator('.arco-modal.object-modal:visible')
  await expect(object).toBeVisible()
  await object.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(object).toBeHidden()
  await picker.getByRole('button', { name: '确定', exact: true }).click()
  await expect(picker).toBeHidden()
  const field = page.locator('.query-fields').getByRole('textbox', { name: '实际数据库表' })
  await expect(field).toHaveValue(/^包含\(/)
  await expect(field).toHaveAttribute('readonly', '')
  await page.getByRole('button', { name: '清除实际数据库表条件', exact: true }).click()
  await expect(
    page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }),
  ).toBeVisible()
})

test('单选查找点行即返回；下拉表（ISDROPDOWN）；子表快速查找', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  const object = page.locator('.arco-modal.object-modal:visible')
  const dropdownMode = e2eSQL('select isdropdown from sys_table where id=971000')
  try {
    e2eSQL("update sys_table set isdropdown='Y' where id=971000")
    await openList(page, 'q4_test_fields')
    await page
      .getByRole('button', { name: /^打开记录 / })
      .first()
      .click()
    await expect(object).toBeVisible()
    await object.getByRole('button', { name: '节点选择引用', exact: true }).click()
    const dropdown = object.getByRole('listbox', { name: '节点下拉选择' })
    await expect(dropdown).toBeVisible()
    await expect(dropdown.getByRole('button', { name: '末页', exact: true })).toBeVisible()
    await object.locator('.object-title').click()
    await expect(dropdown).toBeHidden()
    // Alt+/ opens the lookup from the field (handleDropdownInputKey).
    await object.getByRole('button', { name: '节点选择引用', exact: true }).focus()
    await page.keyboard.press('Alt+/')
    await expect(dropdown).toBeVisible()
    await object.locator('.object-title').click()
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
  } finally {
    e2eSQL(`update sys_table set isdropdown='${dropdownMode}' where id=971000`)
  }
  // 表 object: child 字段 tab has the quick search (条件 … 满足 … 查找).
  await openList(page, 'sys_table')
  await search(page, '名称', '=SYS_TABLE')
  await page
    .getByRole('button', { name: /^打开记录 / })
    .first()
    .click()
  await expect(object).toBeVisible()
  // Single lookup (return_type s): no 确定; clicking a row returns it.
  await object.getByRole('button', { name: '类别选择引用', exact: true }).click()
  const single = page.locator('.reference-modal:visible')
  await expect(single).toBeVisible()
  await expect(single.getByRole('button', { name: '确定', exact: true })).toHaveCount(0)
  await placed(page, single, 0.07)
  await single.locator('.arco-table-body tbody tr.arco-table-tr').first().click()
  await expect(single).toBeHidden()
  await object.locator('.arco-tabs-tab').filter({ hasText: '字段' }).first().click()
  const child = object.locator('.child-card')
  const quick = child.locator('.toolbar-query-actions').getByRole('form', { name: '子表查找' })
  await expect(child.locator('.list-footer .child-quick-search')).toHaveCount(0)
  await expect(
    child.locator('.template-toolbar').getByRole('button', { name: '查找', exact: true }),
  ).toHaveCount(1)
  await expect(quick).toContainText('条件')
  await expect(quick).toContainText('满足')
  const none = page.waitForResponse((r) => r.url().includes('/api/data/sys_column?'))
  await quick.getByRole('textbox', { name: '查找值' }).fill('Z_NO_SUCH_VALUE_Q')
  await quick.getByRole('button', { name: '查找', exact: true }).click()
  expect((await (await none).json()).total).toBe(0)
  await expect(object.locator('.child-card').getByTestId('page-range')).toContainText(
    '第 0–0 条，共 0 条',
  )
  const back = page.waitForResponse((r) => r.url().includes('/api/data/sys_column?'))
  await quick.getByRole('textbox', { name: '查找值' }).fill('')
  await quick.getByRole('button', { name: '查找', exact: true }).click()
  expect((await (await back).json()).total).toBeGreaterThan(0)
  await object.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  const discard = page.getByRole('button', { name: '放弃修改', exact: true })
  if (await discard.isVisible().catch(() => false)) await discard.click()
})
