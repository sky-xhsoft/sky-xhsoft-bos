import { publishConfigurationChange } from './meta-publish'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
async function call(page: Page, path: string, data?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method: data ? 'POST' : 'GET',
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf, 'Idempotency-Key': crypto.randomUUID() },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, data ? 'POST' : 'GET')
  return response.json()
}
async function login(page: Page) {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
async function menu(page: Page, table: string, module = '系统管理') {
  await page.getByRole('button', { name: module, exact: true }).click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function capture(page: Page, name: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await expect(page.locator('.arco-message:visible')).toHaveCount(0)
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
      .toBeLessThanOrEqual(0)
    await page.evaluate(() => {
      window.scrollTo(0, 0)
      document.querySelectorAll('.arco-modal-body').forEach((el) => {
        el.scrollTop = 0
      })
    })
    await page.screenshot({
      path: `${verify}/V-${name}-${width}.png`,
      animations: 'disabled',
    })
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}
async function openRecord(page: Page, id: number, name: string) {
  await page.locator('.query-field').filter({ hasText: /^名称/ }).locator('input').fill(name)
  const search = page.getByRole('button', { name: '查找', exact: true })
  // A visible row can still belong to an initial or filtered grid update.
  await expect(search).not.toHaveClass(/arco-btn-loading/)
  await search.click()
  await expect(page.getByTestId('current-filter')).toContainText(name)
  await expect(search).not.toHaveClass(/arco-btn-loading/)
  const grid = page.locator('.list-grid-container')
  await expect(grid).toBeVisible()
  await expect(grid).not.toHaveAttribute('inert')
  await expect(grid.locator('.ag-overlay-loading-center')).not.toBeVisible()
  await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
  await expect(page.locator('.object-modal .object-form')).toBeVisible()
}

test('V 工作流使用模板：提交、审批锁、轮次、批准和共享对象主从', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await login(page)
  const name = `V模板审批-${Date.now()}`
  const workflowName = `V审批定义-${Date.now()}`
  const metadata = await call(page, '/meta/au_process_tpl')
  expect(metadata.ui['object-actions']).toBe('workflow-actions')
  const workflow = await call(page, '/data/au_process', {
    name: workflowName,
    sys_table_id: metadata.id,
    filterobj: JSON.stringify({ name }),
    priority: 100,
  })
  const phase = await call(page, '/data/au_phase', {
    name: name + '-审批',
    au_process_id: workflow.id,
    orderno: 10,
    permit_num: 1,
  })
  await call(page, '/data/au_phase_user', {
    au_phase_id: phase.id,
    sys_user_id: 1,
  })
  const template = await call(page, '/data/au_process_tpl', {
    name,
    sys_table_id: 10010,
    priority: 10,
  })
  await menu(page, 'au_process')
  await expect(page.locator('.data-page-base .template-toolbar')).toBeVisible()
  const toolbar = await page.locator('.data-page-base .template-toolbar').boundingBox()
  const actions = await page.locator('.data-page-base .toolbar-record-actions').boundingBox()
  expect(Math.abs(toolbar!.x + toolbar!.width - actions!.x - actions!.width)).toBeLessThanOrEqual(
    10,
  )

  await expect(page.locator('.list-grid .ag-row').first()).toBeVisible()
  await capture(page, 'workflow-list')
  await openRecord(page, workflow.id, workflowName)
  await page
    .locator('.object-sections')
    .getByRole('tab')
    .filter({ hasText: '工作流阶段定义' })
    .click()
  await expect(page.locator('.object-modal .child-card')).toBeVisible()
  await capture(page, 'workflow-object')
  await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await menu(page, 'au_process_tpl')
  await openRecord(page, template.id, name)
  await page.getByRole('button', { name: '提交', exact: true }).click()
  const receipt = page.locator('.arco-modal:visible').last()
  await expect(receipt).toContainText('待审批')
  await receipt.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.locator('.object-modal')).toHaveCount(0)
  await page.getByRole('button', { name: `打开记录 ${template.id}`, exact: true }).click()
  await expect(
    page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
  ).toHaveCount(0)
  await expect(page.getByRole('button', { name: '创建工作流', exact: true })).toHaveCount(0)
  const refreshed = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `/api/data/au_process_tpl/${template.id}` &&
      response.request().method() === 'GET',
  )
  await page.locator('.object-toolbar').getByRole('button', { name: '刷新', exact: true }).click()
  await refreshed
  await expect(
    page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
  ).toHaveCount(0)
  await page.getByRole('button', { name: '查看审批与批注', exact: true }).click()
  await page.getByRole('button', { name: '查看工作流', exact: true }).click()
  await expect(page.getByTestId('workflow-history')).toContainText('第 1 轮')
  await page.getByLabel('审批批复').fill('V模板审核通过')
  await page.getByRole('button', { name: '批准(A)', exact: true }).click()
  await expect(page.locator('.d-audit-modal')).toContainText('创建了与当前模板同名的工作流')
  await expect(page.getByRole('button', { name: '批准(A)', exact: true })).toBeDisabled()
  const generated = await call(
    page,
    '/data/au_process?filter=' + encodeURIComponent(JSON.stringify({ name })),
  )
  expect(generated.total).toBe(1)
  await page.locator('.d-audit-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(
    page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
  ).toBeVisible()
  // Closing is ignored while the object reloads after the audit dialog; retry until it closes.
  await expect(async () => {
    await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.locator('.object-modal')).toHaveCount(0, { timeout: 1000 })
  }).toPass()
  await menu(page, 'au_pi_user')
  await expect(page.locator('.data-page-base .list-grid .ag-row').first()).toBeVisible()
  await expect(page.getByRole('button', { name: '＋ 新增', exact: true })).toHaveCount(0)
  await capture(page, 'opinions')
  expect(errors).toEqual([])
})

test('V 元数据扩展：系统命令、权限矩阵、配置维护及专用页密度', async ({ page }) => {
  await login(page)
  await menu(page, 'sys_syscommand')
  await page
    .locator('.b-command-list')
    .getByRole('button', { name: '登录用户信息', exact: true })
    .click()
  const dialog = page.locator('.arco-modal:visible').last()
  await expect(dialog.getByText('admin', { exact: true })).toBeVisible()
  await capture(page, 'system-command')
  await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  const name = `V权限-${Date.now()}`
  const group = await call(page, '/data/sys_groups', {
    name,
    description: 'V模板扩展验收',
  })
  await menu(page, 'sys_groups')
  await openRecord(page, group.id, name)
  await page.getByRole('button', { name: '配置权限', exact: true }).click()
  const matrix = page.getByRole('region', { name: '组权限设置' })
  await expect(matrix).toBeVisible()
  await capture(page, 'permissions')
  await matrix.getByRole('button', { name: '关闭', exact: true }).click()
  await expect(matrix).toBeHidden()
  await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  const configName = `V布局-${Date.now()}`
  const config = await call(page, '/data/sys_objuiconf', {
    name: configName,
    cols: 4,
    defaultaction: 'EDIT',
    tableparamname: 'table',
    pkparamname: 'id',
  })
  await menu(page, 'sys_objuiconf')
  await openRecord(page, config.id, configName)
  await page.getByRole('button', { name: '刷新缓存', exact: true }).click()
  await expect(page.getByText('配置缓存已刷新', { exact: true })).toBeVisible()
  await capture(page, 'config')
  await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await menu(page, 'sys_dw_tools')
  await expect(page.getByRole('region', { name: '可用下载工具' })).toBeVisible()
  await expect(page.locator('aside.sidebar [data-table="f_clobs"]')).toHaveCount(0)
  await capture(page, 'tools')
  await call(page, '/favorites', { table: 'sys_table' })
  await call(page, '/favorites/manage?kind=link', {
    name: 'V收藏验收',
    link: 'https://example.test/v',
    target: '_blank',
    order: 0,
    public: false,
    active: true,
  })
  await menu(page, 'mu_favorite')
  await expect(page.locator('.favorites-page')).toBeVisible()
  await capture(page, 'menu-favorites')
  await menu(page, 'u_favorite')
  await expect(page.locator('.favorites-page')).toBeVisible()
  await capture(page, 'favorites')
})
