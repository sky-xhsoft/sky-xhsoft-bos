import { publishConfigurationChange } from './meta-publish'
import { revealMenu } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'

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

test('M4 B布局与折叠菜单同时保留C查找偏好和参数对象编辑', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  const model = await call(page, 'GET', '/meta/sys_param')
  const table = await call(page, 'GET', `/data/sys_table/${model.id}`)
  const binding = await call(page, 'GET', '/b/layouts/sys_param')
  const options = await call(page, 'GET', '/c/me/options')
  const list = await call(page, 'POST', '/data/sys_listuiconf', {
    name: 'M4_C_LIST',
    liststyle: 'TABLE',
    morestyle: 'NONE',
    columncount: 2,
    columnlengths: '100',
    pagesize: 20,
  })
  const object = await call(page, 'POST', '/data/sys_objuiconf', {
    name: 'M4_C_OBJECT',
    cols: 2,
    defaultaction: 'VIEW',
    tableparamname: 'table',
    pkparamname: 'id',
  })
  const accordion = await call(page, 'POST', '/data/sys_accordion', {
    name: 'M4参数分组',
    sys_tablecategory_id: table.sys_tablecategory_id,
    orderno: '1',
  })
  try {
    await call(page, 'PATCH', `/data/sys_table/${model.id}`, {
      sys_objuiconf_id: object.id,
      sys_accordion_id: accordion.id,
    })
    await call(page, 'PUT', '/b/layouts/sys_param', {
      default_layout: model.layouts[0].id,
      list_ui_id: list.id,
      revision: binding.revision,
    })
    await call(page, 'PATCH', '/c/me/options', {
      version: options.version,
      values: { ...options.values, ISTREE: 'Y', SEARCH_SHOW: 'Y', FAV_SHOW: 'N' },
    })
    await page.reload()
    const tree = page.getByRole('navigation', { name: '树状菜单' })
    await expect(tree).toBeVisible()
    const favorite = tree
      .locator('details')
      .filter({ has: page.locator('summary', { hasText: '我的收藏夹' }) })
    await expect(favorite).not.toHaveAttribute('open')
    await revealMenu(page, 'sys_param')
    const group = tree.locator('summary').filter({ hasText: /^M4参数分组$/ })
    await expect(group).toBeVisible()
    await group.click()
    await page.reload()
    await expect(tree.locator('[data-table="sys_param"]')).toBeHidden()
    await group.click()
    await tree.locator('[data-table="sys_param"]').click()
    await expect(page.locator('.query-fields')).toBeHidden()
    await expect(
      page.locator('.data-page-base').getByRole('combobox', { name: '每页行数' }),
    ).toHaveValue('20')
    await page.getByRole('button', { name: '打开记录 120260', exact: true }).click()
    const dialog = page.locator('.object-modal:visible')
    await expect(dialog.getByRole('button', { name: '进入编辑', exact: true })).toBeVisible()
    await expect(dialog.getByRole('textbox', { name: '当前值', exact: true })).toBeDisabled()
    await expect(dialog.locator('.object-card:not(.object-logs)')).toHaveCSS('--b-object-cols', '2')
    await expect(dialog.locator('.object-field input:enabled')).toHaveCount(0)
    await dialog.getByRole('button', { name: '进入编辑', exact: true }).click()
    await expect(dialog.getByRole('textbox', { name: '当前值', exact: true })).toBeEnabled()
    await expect(dialog.getByRole('button', { name: '保存', exact: true })).toBeVisible()
    await expect(page.locator('.error-alert')).toHaveCount(0)
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  } finally {
    const latest = await call(page, 'GET', '/c/me/options')
    await call(page, 'PATCH', '/c/me/options', { version: latest.version, values: options.values })
    await call(page, 'PATCH', `/data/sys_table/${model.id}`, {
      sys_objuiconf_id: table.sys_objuiconf_id ?? null,
      sys_accordion_id: table.sys_accordion_id ?? null,
    })
    const latestBinding = await call(page, 'GET', '/b/layouts/sys_param')
    await call(page, 'PUT', '/b/layouts/sys_param', {
      ...binding,
      revision: latestBinding.revision,
    })
    await call(page, 'DELETE', `/data/sys_accordion/${accordion.id}`)
    await call(page, 'DELETE', `/data/sys_objuiconf/${object.id}`)
    await call(page, 'DELETE', `/data/sys_listuiconf/${list.id}`)
  }
})
