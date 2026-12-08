import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { crmRows } from './crm-fixture'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

// 第3项（2026-11-13）：列表查询与弹窗查询默认只显示前三行条件，“更多条件”展开其余。
test('R5 查询条件前三行与更多条件', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  await menu(page, 'sys_column')
  const fields = page.locator('.query-fields .query-field')
  await expect(fields.first()).toBeVisible()
  const total = await fields.count()
  expect(total).toBeGreaterThan(12)
  // Four per row in the list: twelve conditions.
  await expect(page.locator('.query-fields .query-field:visible')).toHaveCount(12)
  await page.getByRole('button', { name: '更多条件 ▾', exact: true }).click()
  await expect(page.locator('.query-fields .query-field:visible')).toHaveCount(total)
  await page.getByRole('button', { name: '收起 ▴', exact: true }).click()
  await expect(page.locator('.query-fields .query-field:visible')).toHaveCount(12)

  // Lookup: three per row, nine conditions.
  await menu(page, 'sys_table')
  await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
  const picker = page.locator('.reference-modal:visible')
  const conditions = picker.locator('.reference-conditions .reference-condition')
  await expect(conditions.first()).toBeVisible()
  const all = await conditions.count()
  const visible = picker.locator('.reference-conditions .reference-condition:visible')
  if (all > 9) {
    await expect(visible).toHaveCount(9)
    await picker.getByRole('button', { name: '更多条件 ▾', exact: true }).click()
    await expect(visible).toHaveCount(all)
  } else {
    await expect(visible).toHaveCount(all)
    await expect(picker.getByRole('button', { name: '更多条件 ▾', exact: true })).toHaveCount(0)
  }
  await page.screenshot({ path: `${verify}/R5-lookup-conditions.png` })
})

// 第1项（2026-11-13）：显示控件按原系统（SYS_TABLE：hr 分节、check 勾选框、textarea、button）。
test('R5 对象页按原系统显示控件', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  await menu(page, 'sys_table')
  await page.getByRole('textbox', { name: '名称', exact: true }).fill('SYS_TABLE')
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
  const record = page.locator('.record-modal:visible')
  const headers = record.locator('.object-groups .arco-collapse-item-header')
  for (const title of [
    '视图(虚拟表)选项',
    '界面展示',
    '安全设置',
    '触发器',
    '树型结构设置',
    '其他',
  ])
    await expect(headers.filter({ hasText: title })).toHaveCount(1)
  await expect(record.locator('[data-field-key="ismenuobj"] .arco-checkbox')).toBeVisible()
  const filter = record.locator('[data-field-key="filter"]')
  await expect(filter.getByLabel('条件组合')).toBeVisible()
  await filter.getByRole('button', { name: '切换到 JSON' }).click()
  await expect(filter.locator('textarea')).toBeVisible()
  // 1040 retains the managed button in its field position pending a registered executor.
  await expect(headers.filter({ hasText: '复制表' })).toHaveCount(0)
  const copy = record.getByRole('button', { name: '复制表...', exact: true })
  await expect(copy).toBeVisible()
  await expect(copy).toBeDisabled()
  await expect(record.locator('.object-blank')).not.toHaveCount(0)
  await page.screenshot({ path: `${verify}/R5-object-display.png`, fullPage: true })
})

test('R5 动作定义演示：每个位置一种逻辑', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  await menu(page, 'crm_contact')
  const bars = page.locator('.b-action-bar')
  // Every demo keeps its script in 脚本 (SCRIPTS), as the original's actions do.
  // treenode above the left menu: js popup_window opens a window.
  const popup = page.waitForEvent('popup')
  await page.locator('aside .b-action-bar').getByRole('button', { name: '联系人帮助' }).click()
  const help = await popup
  await expect(help).toHaveURL(new URL('/?from=contact', page.url()).href)
  await help.close()
  await expect(bars.getByRole('button', { name: '联系人链接', exact: true })).toBeVisible()
  // The list menu navigates to accounts.
  await page.locator('main').getByRole('button', { name: '更多操作', exact: true }).first().hover()
  await page.locator('.arco-dropdown-option:visible').filter({ hasText: '打开客户列表' }).click()
  await expect(page.getByRole('heading', { name: '客户', exact: true })).toBeVisible()
  // The accordion action is attached to the contact category.
  await revealMenu(page, 'crm_contact')
  await expect(page.locator('aside').getByText('进入产品列表')).toBeVisible()
  await menu(page, 'crm_contact')
  // An active record: the tab button's FILTER hides it on inactive ones.
  await page.getByRole('button', { name: `打开记录 ${crmRows().contact}`, exact: true }).click()
  const record = page.locator('.record-modal:visible')
  await expect(record.getByRole('button', { name: '打开任务程序' })).toBeVisible()
  // tabbutton js alert with $MAINTABLE$ / $OBJECTID$ replaced.
  await record.getByRole('button', { name: '显示联系人编号' }).click()
  const alertBox = page
    .locator('.arco-modal:visible')
    .filter({ hasText: `联系人 ${crmRows().contact}` })
  await expect(alertBox).toBeVisible()
  await alertBox.getByRole('button', { name: '确定', exact: true }).click()
  // objmenuitem sp: confirm (COMMENTS) then the read-only procedure's message.
  await record.getByLabel('对象操作').getByRole('button', { name: '更多操作', exact: true }).hover()
  await page.locator('.arco-dropdown-option:visible').filter({ hasText: '检查当前联系人' }).click()
  await page
    .locator('.arco-modal:visible')
    .filter({ hasText: '确认检查联系人？' })
    .getByRole('button', { name: '确定', exact: true })
    .click()
  await expect(page.locator('.arco-message').filter({ hasText: '已检查联系人' })).toBeVisible()
  await page.screenshot({ path: `${verify}/R5-demo-actions.png` })
})

test('I5 动作定义可编辑受管选项与显示条件', async ({ page }) => {
  await login(page)
  await menu(page, 'sys_action')
  await page.getByRole('button', { name: '＋ 新增', exact: true }).first().click()
  const record = page.locator('.record-modal:visible')
  const options = record.locator('[data-field-key="managed_options"]')
  await options.getByRole('button', { name: '添加参数' }).click()
  await options.getByLabel('参数 1 参数键').fill('target')
  await options.getByLabel('参数 1 显示名称').fill('目标')
  await expect(options).not.toContainText('[object Object]')
  const filter = record.locator('[data-field-key="filter"]')
  await filter.getByLabel('条件组合').selectOption('and')
  await filter.getByRole('button', { name: '切换到 JSON' }).click()
  await expect(filter.locator('textarea')).toHaveValue(/"kind":\s*"and"/)
})
