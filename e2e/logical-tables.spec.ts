import { publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

function sql(query: string) {
  const target = new URL(process.env.E2E_DATABASE_URL!)
  if (
    !/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(target.pathname) ||
    target.username !== 'xhsky_owner'
  )
    throw new Error('Isolated xhsky_e2e* database required')
  const result = execFileSync('psql', ['-X', '-qAt', '-v', 'ON_ERROR_STOP=1'], {
    input: query,
    env: {
      ...process.env,
      PGDATABASE: target.pathname.slice(1),
      PGHOST: target.hostname,
      PGPORT: target.port || '5432',
      PGUSER: 'xhsky_owner',
      PGPASSWORD: decodeURIComponent(target.password),
    },
    encoding: 'utf8',
  }).trim()
  publishSQLConfiguration(query)
  return result
}

test('big-b：逻辑菜单、字段子集、真实写入与回调、树节点维护和子表', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 })
  sql(`insert into sys_refbytable(id,sys_table_id,sys_refby_table_id,sys_refby_column_id,description,assoctype,isactive)
       values(971240,971200,971200,971203,'下级节点','n','Y')`)
  try {
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await revealMenu(page, 'q4_test_tree_east')
    await page.locator('aside [data-table="q4_test_tree_east"]').last().click()
    await expect(page.getByRole('heading', { name: '东区逻辑树', exact: true })).toBeVisible()
    const grid = page.locator('.workspace > .data-table, .workspace .list-grid-container').last()
    await page
      .getByLabel('树形显示', { exact: true })
      .getByRole('button', { name: '全部展开' })
      .click()
    await expect(page.locator('.workspace .ag-row[row-id]')).toHaveCount(6)
    await expect(page.locator('.workspace [row-id="971104"]')).toHaveCount(0)
    const model = await (await page.request.get('/api/meta/q4_test_tree_east')).json()
    expect(model.real_table).toBe('q4_test_tree_node')
    expect(model.fields.some((f: { key: string }) => f.key === 'private_note')).toBe(false)
    const modal = page.locator('.object-modal')
    const toolbar = modal.locator('.object-toolbar').first()
    const save = async (status: number) => {
      const response = page.waitForResponse(
        (r) =>
          r.url().includes('/api/data/q4_test_tree_east') &&
          ['POST', 'PATCH'].includes(r.request().method()),
      )
      await toolbar.getByRole('button', { name: '保存', exact: true }).click()
      const result = await response
      expect(result.status()).toBe(status)
      return result.json()
    }
    const close = async () => {
      await expect(toolbar.getByRole('button', { name: '保存', exact: true })).toBeEnabled()
      await expect(toolbar.getByRole('button', { name: '保存', exact: true })).not.toHaveClass(
        /arco-btn-loading/,
      )
      await expect(
        page.locator('.arco-spin-loading:visible, .ag-overlay-loading-center:visible'),
      ).toHaveCount(0)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(modal).toHaveCount(0)
    }
    await page.getByRole('button', { name: '＋ 新增', exact: true }).first().click()
    await modal.getByRole('textbox', { name: '东区名称', exact: true }).fill('BBUI-parent')
    await expect(modal.locator('[data-field-key="private_note"]')).toHaveCount(0)
    const parent = await save(201)
    await close()
    await page.getByRole('button', { name: '＋ 新增', exact: true }).first().click()
    await modal.getByRole('textbox', { name: '东区名称', exact: true }).fill('BBUI-child')
    const reference = modal.getByRole('combobox', { name: '父节点', exact: true })
    await reference.fill('BBUI-parent')
    const resolved = page.waitForResponse((r) => r.url().includes('/references/971200?limit=2&ak='))
    await reference.press('Enter')
    expect((await (await resolved).json())[0].id).toBe(parent.id)
    const child = await save(201)
    let physical = await (await page.request.get(`/api/data/q4_test_tree_node/${child.id}`)).json()
    expect(physical).toMatchObject({ name: 'BBUI-child', parent_id: parent.id, callback_count: 1 })
    expect(
      (await (await page.request.get(`/api/data/q4_test_tree_node/${parent.id}`)).json()).issummary,
    ).toBe('Y')
    await modal.getByRole('textbox', { name: '东区名称', exact: true }).fill('BBUI-updated')
    await save(200)
    physical = await (await page.request.get(`/api/data/q4_test_tree_node/${child.id}`)).json()
    expect(physical).toMatchObject({ name: 'BBUI-updated', callback_count: 2 })
    // The logical FILTER remains a write boundary, including values changed in a form.
    await modal.getByRole('textbox', { name: '区域', exact: true }).fill('NORTH')
    await save(403)
    expect(
      (await (await page.request.get(`/api/data/q4_test_tree_node/${child.id}`)).json()).region,
    ).toBe('EAST')
    await modal.getByRole('textbox', { name: '区域', exact: true }).fill('EAST')
    await modal.getByRole('textbox', { name: '东区名称', exact: true }).fill('BBUI-final')
    await save(200)
    await close()
    await page
      .getByLabel('树形显示', { exact: true })
      .getByRole('button', { name: '全部展开' })
      .click()
    await expect(grid.locator(`[row-id="${child.id}"] .bb-tree-cell`)).toHaveAttribute(
      'data-depth',
      '1',
    )
    // A tree row can render twice (pinned and scrolling parts); either button opens it.
    await page
      .getByRole('button', { name: `打开记录 ${parent.id}`, exact: true })
      .first()
      .click()
    await modal.getByRole('tab', { name: '下级节点 (1)', exact: true }).click()
    await expect(modal.getByLabel('树形显示', { exact: true })).toBeVisible()
    await expect(modal.locator('.ag-row[row-id]')).toHaveCount(1)
    await expect(modal.locator('.bb-tree-cell')).toContainText('BBUI-final')
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/bb-logical-child-tree-1440.png`,
      fullPage: true,
    })
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(modal.getByLabel('树形显示', { exact: true })).toBeVisible()
    await expect(modal.locator('.bb-tree-cell')).toContainText('BBUI-final')
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/bb-logical-child-tree-390.png`,
      fullPage: true,
    })
    await page.setViewportSize({ width: 1440, height: 1000 })
    await close()
    await page
      .getByLabel('树形显示', { exact: true })
      .getByRole('button', { name: '全部展开' })
      .click()
    // A tree row can render twice (pinned and scrolling parts); either button opens it.
    await page
      .getByRole('button', { name: `打开记录 ${child.id}`, exact: true })
      .first()
      .click()
    await toolbar.getByRole('button', { name: '删除对象', exact: true }).click()
    await page.getByRole('button', { name: '确认删除', exact: true }).click()
    await expect(modal).toHaveCount(0)
    expect((await page.request.get(`/api/data/q4_test_tree_node/${child.id}`)).status()).toBe(404)
  } finally {
    sql(`update q4_test_tree_node set parent_id=null where name like 'BBUI-%';
         delete from q4_test_tree_node where name like 'BBUI-%';
         delete from sys_refbytable where id=971240`)
  }
})
