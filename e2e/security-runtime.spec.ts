import { publishConfigurationChange } from './meta-publish'
import { crmItem, crmRows } from './crm-fixture'
import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-b'
async function login(page: Page, landing = '表') {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  // The subsystem lands on its overview; the 表 list is opened from the sidebar.
  if (landing === '表') await openTables(page)
  await expect(page.getByRole('heading', { name: landing, exact: true })).toBeVisible()
}
async function call(page: Page, method: string, path: string, data?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBe(true)
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function menu(page: Page, label: string) {
  await revealMenu(page, label)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: new RegExp('^▤?' + label + '$') })
    .click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
async function screenshot(page: Page, name: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await page.screenshot({
      path: `${verify}/B-${name}-${width}.png`,
      animations: 'disabled',
      fullPage: true,
    })
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}
test('B 目录权限矩阵：钻取、全选、范围草稿与提交', async ({ page }) => {
  await login(page, '系统管理')
  await revealMenu(page, 'sys_groups')
  await page.locator('aside [data-table="sys_groups"]').last().click()
  await expect(page.getByRole('heading', { name: '用户权限', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  const object = page.locator('.object-modal:visible')
  const name = 'B_E2E_' + Date.now().toString().slice(-8)
  await object.getByRole('textbox', { name: '名称', exact: true }).fill(name)
  await object.getByRole('textbox', { name: '描述', exact: true }).fill('权限矩阵测试')
  const saved = page.waitForResponse(
    (r) => r.url().endsWith('/api/data/sys_groups') && r.request().method() === 'POST',
  )
  await object.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
  const id = (await (await saved).json()).id as number
  try {
    await object.getByRole('button', { name: '配置权限', exact: true }).click()
    const matrix = page.getByRole('region', { name: '组权限设置' })
    await expect(matrix).toBeVisible()
    const data = await call(page, 'GET', `/b/groups/${id}/permissions`)
    const row = data.rows.find((r: { table: string }) => r.table === 'sys_users')
    const tree = matrix.getByRole('navigation', { name: '目录树' })
    await tree.getByRole('button', { name: row.subsystem, exact: true }).click()
    await tree.getByRole('button', { name: row.category, exact: true }).click()
    await matrix.getByRole('textbox', { name: '搜索表或目录' }).fill('sys_users')
    const userRow = matrix.getByRole('row').filter({
      has: page.getByRole('checkbox', { name: `${row.label} 行全选`, exact: true }),
    })
    await matrix.getByRole('checkbox', { name: '全选当前列表', exact: true }).check()
    await expect(
      userRow.getByRole('checkbox', { name: `${row.label} 读`, exact: true }),
    ).toBeChecked()
    await matrix.getByRole('button', { name: '撤销全部修改', exact: true }).click()
    await expect(
      userRow.getByRole('checkbox', { name: `${row.label} 读`, exact: true }),
    ).not.toBeChecked()
    await userRow.getByRole('checkbox', { name: `${row.label} 行全选`, exact: true }).check()
    await screenshot(page, 'permission-matrix')
    await userRow.getByRole('button', { name: '设置', exact: true }).click()
    const range = matrix.locator('.b-scope-panel')
    await range.getByRole('combobox', { name: '条件组合' }).selectOption('predicate')
    await range.getByRole('combobox', { name: '范围字段' }).selectOption('id')
    await range.getByRole('spinbutton', { name: '条件值' }).fill('1')
    await range.getByRole('button', { name: '取消', exact: true }).click()
    await page
      .locator('.arco-modal-simple')
      .getByRole('button', { name: '继续编辑', exact: true })
      .click()
    await expect(range.getByRole('spinbutton', { name: '条件值' })).toHaveValue('1')
    await range.getByRole('button', { name: '取消', exact: true }).click()
    await page
      .locator('.arco-modal-simple')
      .getByRole('button', { name: '放弃修改', exact: true })
      .click()
    await expect(range).toBeHidden()
    await matrix.getByRole('button', { name: /^提交/ }).click()
    await expect(page.getByText('保存成功，已生效', { exact: true })).toBeVisible()
    const after = await call(page, 'GET', `/b/groups/${id}/permissions`)
    expect(after.rows.filter((r: { permission: number }) => r.permission > 0)).toHaveLength(1)
    expect(after.rows.find((r: { table: string }) => r.table === 'sys_users').permission).toBe(31)
    expect(after.last_modified.at).toBeTruthy()
    await expect(
      userRow.getByRole('checkbox', { name: `${row.label} 读`, exact: true }),
    ).toBeChecked()
    await screenshot(page, 'permission-directory')
    await userRow.getByRole('button', { name: '设置', exact: true }).click()
    await range.getByRole('combobox', { name: '条件组合' }).selectOption('predicate')
    await range.getByRole('combobox', { name: '范围字段' }).selectOption('id')
    await range.getByRole('combobox', { name: '取值来源' }).selectOption('userId')
    await expect(range.getByLabel('条件值', { exact: true })).toHaveCount(0)
    await range.getByRole('textbox', { name: '范围说明' }).fill('仅当前用户')
    await screenshot(page, 'permission-range')
    await range.getByRole('button', { name: '确定', exact: true }).click()
    const committed = page.waitForResponse(
      (r) => r.url().endsWith(`/api/b/groups/${id}/permissions`) && r.request().method() === 'PUT',
    )
    await matrix.getByRole('button', { name: /^提交/ }).click()
    expect((await committed).status()).toBe(200)
    const scoped = await call(page, 'GET', `/b/groups/${id}/permissions`)
    expect(scoped.rows.find((r: { table: string }) => r.table === 'sys_users').scope).toEqual({
      kind: 'predicate',
      field: 'id',
      op: 'eq',
      context: 'userId',
    })
  } finally {
    await call(page, 'DELETE', `/data/sys_groups/${id}`)
  }
})
test('B 用户维护：新增、成员、修改密码、作废和恢复，无需重载即可登录授权表', async ({
  page,
  browser,
}) => {
  test.setTimeout(120000)
  await login(page)
  const publication = await call(page, 'GET', '/b/commands/RELOAD_SCHEMA')
  let reloads = 0
  page.on('request', (request) => {
    if (request.method() === 'POST' && /\/(?:RELOAD_SCHEMA|b\/publish)$/.test(request.url()))
      reloads++
  })
  const suffix = Date.now().toString().slice(-8)
  const group = await call(page, 'POST', '/data/sys_groups', {
    name: 'B_UI_' + suffix,
  })
  await call(page, 'PUT', `/b/groups/${group.id}/grade`, { grade: 50 })
  await menu(page, '用户')
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  const object = page.locator('.object-modal:visible')
  await object.getByRole('textbox', { name: '名称', exact: true }).fill('b_ui_' + suffix)
  await object.getByRole('textbox', { name: '真实姓名', exact: true }).fill('B 用户测试')
  await object.getByRole('textbox', { name: '邮件', exact: true }).fill('b-ui@example.test')
  const saved = page.waitForResponse(
    (r) => r.url().endsWith('/api/data/sys_users') && r.request().method() === 'POST',
  )
  await object.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
  const response = await saved
  expect(response.status(), await response.text()).toBe(201)
  const uid = (await response.json()).id as number
  try {
    await object
      .getByRole('combobox', { name: '选择成员', exact: true })
      .selectOption(String(group.id))
    await object.getByRole('button', { name: '添加成员', exact: true }).click()
    await expect(object.getByRole('region', { name: '组成员' })).toContainText('50')
    await screenshot(page, 'user-membership')
    await object
      .locator('.object-form')
      .getByRole('button', { name: '修改密码', exact: true })
      .click()
    const password = page.locator('.arco-modal:visible').last()
    await password.locator('input[type=password]').nth(0).fill('Local-UI-password-2026')
    await password.locator('input[type=password]').nth(1).fill('Local-UI-password-2026')
    await screenshot(page, 'change-password')
    await password.getByRole('button', { name: '确定修改密码', exact: true }).click()
    await expect(page.getByText('密码修改成功！旧会话已撤销', { exact: true })).toBeVisible()
    // CX-8: the admin's new user and group are live; no schema reload is used.
    const permissions = await call(page, 'GET', `/b/groups/${group.id}/permissions`)
    const contact = permissions.rows.find((row: { table: string }) => row.table === 'crm_contact')
    expect(contact).toBeTruthy()
    await call(page, 'PUT', `/b/groups/${group.id}/permissions`, {
      version: permissions.version,
      changes: [{ directory_id: contact.directory_id, permission: 1, scope: { kind: 'true' } }],
    })
    const userContext = await browser.newContext({ baseURL: new URL(page.url()).origin })
    try {
      const userPage = await userContext.newPage()
      await userPage.goto('/')
      await userPage.getByRole('textbox', { name: '用户名', exact: true }).fill('b_ui_' + suffix)
      await userPage
        .getByRole('textbox', { name: '密码', exact: true })
        .fill('Local-UI-password-2026')
      await userPage.getByRole('button', { name: '登录', exact: true }).click()
      await expect(userPage.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
      // The default subsystem filter omits CRM. Change it on the existing session.
      expect(
        (await (await userPage.request.get('/api/menu')).json()).some(
          (item: { table: string }) => item.table === 'crm_contact',
        ),
      ).toBe(false)
      await call(page, 'PATCH', `/data/sys_users/${uid}`, { subsystems: contact.subsystem })
      await userPage.reload()
      await revealMenu(userPage, 'crm_contact')
      await userPage.locator('aside [data-table="crm_contact"]').last().click()
      await expect(userPage.locator('.ag-root').first()).toBeVisible()
      expect((await userPage.request.get('/api/data/crm_contact')).status()).toBe(200)
      for (const width of [1440, 390]) {
        await userPage.setViewportSize({ width, height: 1000 })
        await expect
          .poll(() => userPage.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
          .toBe(true)
        await userPage.screenshot({
          path: `${verify}/CX-8-new-user-authorized-${width}.png`,
          animations: 'disabled',
        })
      }
    } finally {
      await userContext.close()
    }
    const after = await call(page, 'GET', '/b/commands/RELOAD_SCHEMA')
    expect(after.current.version).toBe(publication.current.version)
    expect(after.count).toBe(publication.count)
    expect(reloads).toBe(0)

    await object.getByRole('button', { name: '作废', exact: true }).click()
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '确定', exact: true })
      .click()
    await expect(object.getByRole('button', { name: '恢复', exact: true })).toBeVisible()
    await object.getByRole('button', { name: '恢复', exact: true }).click()
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '确定', exact: true })
      .click()
    await expect(object.getByRole('button', { name: '作废', exact: true })).toBeVisible()
    await object.getByRole('button', { name: '移除成员', exact: true }).click()
    await expect(object.getByRole('region', { name: '组成员' })).toContainText('暂无成员关系')
    const user = await call(page, 'GET', `/data/sys_users/${uid}`)
    expect(user.sgrade).toBe(0)
    expect(Object.keys(user)).not.toContain('password_hash')
  } finally {
    await call(page, 'DELETE', `/data/sys_groups/${group.id}`)
    await call(page, 'PUT', `/b/sys_users/${uid}/active`, { active: false })
  }
})
test('B 动作运行：七个位置、确认取消与注册处理器', async ({ page }) => {
  await login(page)
  // The installed CRM fixture supplies the seven placements with supported scripts.
  const label = 'B 测试注册动作'
  const action = await call(page, 'POST', '/data/sys_action', {
    name: 'B_UI_REGISTERED',
    description: label,
    sys_table_id: crmItem('crm_contact'),
    priority: 99,
    displaytype: 'listbutton',
    actiontype: 'js',
    scripts: 'go:metadata.reload',
    saveobj: 'none',
    comments: '请确认执行测试动作',
  })
  try {
    await revealMenu(page, 'crm_contact')
    await page.locator('aside [data-table="crm_contact"]').last().click()
    let runs = 0
    const endpoint = `/api/b/actions/crm_contact/${action.id}/execute`
    page.on('request', (r) => {
      if (new URL(r.url()).pathname === endpoint && r.method() === 'POST') runs++
    })
    const run = page.getByRole('button', { name: label, exact: true })
    const confirmation = page
      .locator('.arco-modal:visible')
      .filter({ hasText: '请确认执行测试动作' })
    await run.click()
    await confirmation.getByRole('button', { name: '取消', exact: true }).click()
    await expect(confirmation).toBeHidden()
    expect(runs).toBe(0)
    await run.click()
    const executed = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === endpoint && response.request().method() === 'POST',
    )
    await confirmation.getByRole('button', { name: '确定', exact: true }).click()
    const result = await executed
    expect(result.ok(), await result.text()).toBe(true)
    expect(await result.json()).toMatchObject({ code: 2, message: '已重新装载系统结构' })
    await expect(page.getByText('已重新装载系统结构', { exact: true })).toBeVisible()
    expect(runs).toBe(1)
    await expect(page.getByRole('button', { name: '联系人链接', exact: true })).toBeEnabled()
    await page.getByRole('button', { name: '更多操作', exact: true }).first().hover()
    await expect(
      page.locator('.arco-dropdown-option:visible').filter({ hasText: /^打开客户列表$/ }),
    ).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.locator('aside').getByRole('button', { name: '联系人帮助' })).toBeEnabled()
    await expect(page.locator('aside').getByRole('button', { name: /进入产品列表/ })).toBeEnabled()
    await screenshot(page, 'action-positions-list')
    await page.getByRole('button', { name: `打开记录 ${crmRows().contact}`, exact: true }).click()
    const object = page.locator('.object-modal:visible')
    await expect(object.getByRole('button', { name: '打开任务程序', exact: true })).toBeEnabled()
    await expect(object.getByRole('button', { name: '显示联系人编号', exact: true })).toBeEnabled()
    await object
      .getByLabel('对象操作')
      .getByRole('button', { name: '更多操作', exact: true })
      .hover()
    await expect(
      page.locator('.arco-dropdown-option:visible').filter({ hasText: /^检查当前联系人$/ }),
    ).toBeVisible()
    await expect(object).toBeVisible()
    await screenshot(page, 'action-positions-object')
  } finally {
    await call(page, 'DELETE', `/data/sys_action/${action.id}`)
  }
})

test('B 只读账号：按钮、对象字段与旧页面收权', async ({ page, browser }) => {
  await login(page)
  const suffix = Date.now().toString().slice(-8)
  const username = 'b_reader_' + suffix
  const user = await call(page, 'POST', '/data/sys_users', {
    name: username,
    truename: 'B 只读测试',
    email: 'b-reader@example.test',
  })
  await call(page, 'POST', `/b/users/${user.id}/password`, {
    password: 'Local-reader-password-2026',
    confirm: 'Local-reader-password-2026',
  })
  await call(page, 'PUT', '/b/memberships', {
    user_id: user.id,
    group_id: 2,
    add: true,
  })
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
  })
  const reader = await context.newPage()
  try {
    await reader.goto(page.url())
    await reader.getByRole('textbox', { name: '用户名', exact: true }).fill(username)
    await reader
      .getByRole('textbox', { name: '密码', exact: true })
      .fill('Local-reader-password-2026')
    await reader.getByRole('button', { name: '登录', exact: true }).click()
    await reader.getByRole('button', { name: '系统管理', exact: true }).click()
    await openTables(reader)
    await expect(reader.getByRole('heading', { name: '表', exact: true })).toBeVisible()
    await expect(reader.getByRole('button', { name: '＋ 新增', exact: true })).toHaveCount(0)
    await expect(reader.getByRole('button', { name: '删除', exact: true })).toHaveCount(0)
    await reader
      .getByRole('button', { name: /^打开记录 / })
      .first()
      .click()
    const object = reader.locator('.object-modal:visible')
    await expect(
      object.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
    ).toHaveCount(0)
    // W requires readonly fields to render text, while preserving the record's values.
    const id = Number(
      (await object.locator('.object-title .arco-tag').innerText()).replace('#', '').trim(),
    )
    const row = await (
      await reader.request.get(new URL(`/api/data/sys_table/${id}`, page.url()).href)
    ).json()
    for (const [key, label] of [
      ['description', '显示名称'],
      ['name', '名称'],
    ]) {
      const field = object.locator(`[data-field-key="${key}"]`)
      await expect(field.locator('input, textarea, select, [contenteditable="true"]')).toHaveCount(
        0,
      )
      await expect(field.locator(`.field-readonly[aria-label="${label}"]`)).toHaveText(row[key!])
    }
    await screenshot(reader, 'readonly-object')
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await call(page, 'PUT', '/b/memberships', {
      user_id: user.id,
      group_id: 2,
      add: false,
    })
    expect(
      (await reader.request.get(new URL('/api/meta/sys_table', page.url()).href)).status(),
    ).toBe(403)
    await reader.reload()
    await expect(reader.getByRole('button', { name: '退出登录' })).toBeVisible()
    await expect(reader.locator('aside.sidebar').getByRole('menuitem')).toHaveCount(0)
    expect(
      (await reader.request.get(new URL('/api/data/sys_table', page.url()).href)).status(),
    ).toBe(403)
  } finally {
    await context.close()
    await call(page, 'PUT', '/b/memberships', {
      user_id: user.id,
      group_id: 2,
      add: false,
    })
    await call(page, 'PUT', `/b/sys_users/${user.id}/active`, { active: false })
  }
})
