import { publishConfigurationChange } from './meta-publish'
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
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function call(page: Page, path: string, body?: unknown, method = body ? 'POST' : 'GET') {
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
async function editMode(page: Page) {
  const toggle = page.getByRole('switch', { name: '编辑模式', exact: true })
  if ((await toggle.getAttribute('aria-checked')) !== 'true') await toggle.click()
}

test('CX2 列表多值选项三种控件保存一致', async ({ page }) => {
  test.setTimeout(120000)
  await login(page)
  const metadata = await call(page, '/meta/sys_limitvalue_group')
  const field = metadata.fields.find((f: { key: string }) => f.key === 'comments')
  const old = await call(page, `/data/sys_column/${field.id}`)
  const row = await call(page, '/data/sys_limitvalue_group', { name: 'CX2多值列表' })
  try {
    for (const kind of ['checkbox-group', 'multiselect', 'popup-multi']) {
      await call(
        page,
        `/data/sys_column/${field.id}`,
        { displaytype: kind, sys_limitvalue_group_id: 143 },
        'PATCH',
      )
      await call(page, `/data/sys_limitvalue_group/${row.id}`, { comments: 'byPage' }, 'PATCH')
      await menu(page, 'sys_table')
      await menu(page, 'sys_limitvalue_group')
      await page.getByRole('textbox', { name: '名称', exact: true }).fill('CX2多值列表')
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await editMode(page)
      await page.getByRole('button', { name: `编辑${field.label} ${row.id}`, exact: true }).click()
      const dialog = page
        .locator('.arco-modal:visible')
        .filter({ hasText: `编辑 - ${field.label}` })
      if (kind === 'checkbox-group')
        await dialog
          .locator('.arco-checkbox')
          .filter({ has: page.locator('input[value="select"]') })
          .click()
      else if (kind === 'multiselect') {
        await dialog.locator('.arco-select-view').click()
        await page
          .locator('.arco-select-option:visible')
          .filter({ hasText: /^下拉框选项$/ })
          .click()
        await page.keyboard.press('Escape')
      } else {
        await dialog.locator('input').click()
        const options = page.locator('.option-modal:visible')
        await options
          .locator('.arco-checkbox')
          .filter({ has: page.locator('input[value="select"]') })
          .click()
        await options.getByRole('button', { name: '确定', exact: true }).click()
      }
      await dialog.getByRole('button', { name: '确定', exact: true }).click()
      await page.getByRole('button', { name: '保存修改 (1)', exact: true }).click()
      await expect
        .poll(async () => (await call(page, `/data/sys_limitvalue_group/${row.id}`)).comments)
        .toBe('byPage,select')
    }
    await page.screenshot({ path: `${process.env.VERIFY_DIR}/CX2-inline-options.png` })
  } finally {
    await call(
      page,
      `/data/sys_column/${field.id}`,
      { displaytype: old.displaytype, sys_limitvalue_group_id: old.sys_limitvalue_group_id },
      'PATCH',
    )
    await call(page, `/data/sys_limitvalue_group/${row.id}`, undefined, 'DELETE')
  }
})

test('CX2 列表图片上传并保存后重读', async ({ page }) => {
  await login(page)
  // Restore the shared test record's photo afterwards: other specs upload the same image.
  const original = (await call(page, '/data/q4_test_fields/974201')).photo ?? null
  test.info().annotations.push({ type: 'restore', description: String(original) })
  await menu(page, 'q4_test_fields')
  await editMode(page)
  await page.getByRole('button', { name: '编辑图片 974201', exact: true }).click()
  const dialog = page.locator('.arco-modal:visible').filter({ hasText: '编辑 - 图片' })
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
    'base64',
  )
  await dialog
    .locator('input[type=file]')
    .setInputFiles({ name: 'inline.png', mimeType: 'image/png', buffer: png })
  const address = dialog.getByRole('textbox', { name: '图片', exact: true })
  await expect(address).toHaveValue(/^\/api\/files\/[0-9a-f]{32}$/)
  const url = await address.inputValue()
  await dialog.getByRole('button', { name: '确定', exact: true }).click()
  await page.getByRole('button', { name: '保存修改 (1)', exact: true }).click()
  await expect.poll(async () => (await call(page, '/data/q4_test_fields/974201')).photo).toBe(url)
  expect((await page.request.get(url)).ok()).toBeTruthy()
  await page.screenshot({ path: `${process.env.VERIFY_DIR}/CX2-inline-image.png` })
  await call(page, '/data/q4_test_fields/974201', { photo: original }, 'PATCH')
})

test('CX2 列表多值引用保留集合修订号', async ({ page }) => {
  await login(page)
  const metadata = await call(page, '/meta/sys_tablecategory')
  const field = metadata.fields.find((f: { key: string }) => f.key === 'sys_subsystem_id')
  const old = await call(page, `/data/sys_column/${field.id}`)
  const left = await call(page, '/data/sys_subsystem', { name: 'CX2引用甲' })
  const right = await call(page, '/data/sys_subsystem', { name: 'CX2引用乙' })
  let id: number | undefined
  try {
    await call(page, `/data/sys_column/${field.id}`, { displaytype: 'popup-multi' }, 'PATCH')
    id = (
      await call(page, '/data/sys_tablecategory', {
        name: 'CX2多值引用',
        sys_subsystem_id: { ids: [left.id], _revision: 0 },
      })
    ).id
    await menu(page, 'sys_tablecategory')
    await page.getByRole('textbox', { name: '名称', exact: true }).fill('CX2多值引用')
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await editMode(page)
    await page.getByRole('button', { name: `编辑${field.label} ${id}`, exact: true }).click()
    const picker = page.locator('.reference-modal:visible')
    await picker.getByRole('textbox', { name: '名称', exact: true }).fill('CX2引用乙')
    await picker.getByRole('button', { name: '查找', exact: true }).click()
    await picker
      .locator('.arco-table-tr')
      .filter({ hasText: 'CX2引用乙' })
      .locator('.arco-checkbox')
      .click()
    await picker.getByRole('button', { name: '确定', exact: true }).click()
    await page.getByRole('button', { name: '保存修改 (1)', exact: true }).click()
    await expect
      .poll(
        async () => (await call(page, `/data/sys_tablecategory/${id}`)).sys_subsystem_id._revision,
      )
      .toBe(2)
    const value = (await call(page, `/data/sys_tablecategory/${id}`)).sys_subsystem_id
    expect(value.ids.sort((a: number, b: number) => a - b)).toEqual(
      [left.id, right.id].sort((a, b) => a - b),
    )
    await page.screenshot({ path: `${process.env.VERIFY_DIR}/CX2-inline-references.png` })
  } finally {
    if (id) await call(page, `/data/sys_tablecategory/${id}`, undefined, 'DELETE')
    await call(page, `/data/sys_column/${field.id}`, { displaytype: old.displaytype }, 'PATCH')
    await call(page, `/data/sys_subsystem/${left.id}`, undefined, 'DELETE')
    await call(page, `/data/sys_subsystem/${right.id}`, undefined, 'DELETE')
  }
})
