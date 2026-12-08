import { publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect, type Locator } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

/** Open the query area once the list is ready (isVisible() does not wait and could close it). */
async function openQuery(query: Locator) {
  const toggle = query.locator('.query-toggle')
  await expect(toggle).toBeVisible()
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
}

test('Z SYS_TABLE 对象页显示原程序字段，移植后的回调开关已启用', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await revealMenu(page, 'sys_table')
  await page.locator('aside [data-table="sys_table"]').last().click()
  const query = page.locator('.query-card')
  const byName = query.getByRole('textbox', { name: '名称', exact: true })
  await openQuery(query)
  await byName.fill('SYS_COLUMN')
  // The query area has no buttons of its own: Enter (or the toolbar 查找) runs it.
  await byName.press('Enter')
  await page.getByRole('button', { name: '打开记录 10003', exact: true }).click()
  const modal = page.locator('.object-modal')
  await expect(modal).toBeVisible()
  await expect(modal).not.toHaveClass(/zoom-modal-enter-active/)
  for (const [label, program] of [
    ['AC程序', 'AD_COLUMN_AC'],
    ['AM程序', 'AD_COLUMN_AM'],
  ]) {
    const field = modal.getByRole('textbox', { name: label, exact: true })
    await field.scrollIntoViewIfNeeded()
    await expect(field).toHaveValue(program)
  }
  const response = await page.request.get('/api/data/sys_table/10003')
  expect(response.ok()).toBeTruthy()
  const row = await response.json()
  // AD_COLUMN_AC/AM are ported (Z 0802), so the original switches are restored to Y.
  expect(row.has_trig_ac).toBe('Y')
  expect(row.has_trig_am).toBe('Y')
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/Z-ad-table-programs-1440.png`,
    animations: 'disabled',
  })
})

function sql(query: string) {
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
  // Same isolation rule as scripts/e2e.sh: only the disposable E2E database may be written.
  if (
    !/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(parsed.pathname) ||
    decodeURIComponent(parsed.username) !== 'xhsky_owner'
  )
    throw new Error('Isolated xhsky_e2e* database required')
  const result = execFileSync('psql', ['-X', '-qAt', '-v', 'ON_ERROR_STOP=1', '-c', query], {
    env: {
      ...process.env,
      PGDATABASE: parsed.pathname.slice(1),
      PGHOST: parsed.hostname,
      PGPORT: parsed.port || '5432',
      PGUSER: 'xhsky_owner',
      PGPASSWORD: decodeURIComponent(parsed.password),
    },
    encoding: 'utf8',
  }).trim()
  publishSQLConfiguration(query)
  return result
}

test('Z AD_SEQUENCE_BD 原报错：被有效字段使用的序号不能删除', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  const name = `ZSEQ${Date.now()}`
  const seq = Number(
    sql(
      `insert into sys_sequence(name,description,vformat,incrementno,startno,cycletype,isactive) values('${name}','Z序号','{next}',1,1,'N','Y') returning id`,
    ),
  )
  // Bind a registered physical field so this fixture passes the same publisher as user edits.
  const column = JSON.parse(
    sql(`select row_to_json(c) from (
      select id,obtainmanner,sequencename from sys_column
      where sys_table_id=10008 and dbname='DESCRIPTION' and isactive='Y'
    ) c`),
  ) as { id: number; obtainmanner: string | null; sequencename: string | null }
  const literal = (value: string | null) =>
    value === null ? 'null' : "'" + value.replaceAll("'", "''") + "'"
  try {
    sql(`update sys_column set obtainmanner='sheetNo',sequencename='${name}' where id=${column.id}`)
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await revealMenu(page, 'sys_sequence')
    await page.locator('aside [data-table="sys_sequence"]').last().click()
    const query = page.locator('.query-card')
    const byName = query.getByRole('textbox', { name: '名称', exact: true })
    await openQuery(query)
    await expect(page.locator('.ag-overlay-loading-wrapper')).not.toBeVisible()
    await byName.fill(name)
    await Promise.all([
      page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          url.pathname === '/api/data/sys_sequence' &&
          (url.searchParams.get('filter') ?? '').includes(name) &&
          response.ok()
        )
      }),
      byName.press('Enter'),
    ])
    // AG Grid keeps retiring rows during its animation; wait for the final filtered grid.
    await expect(page.locator('.ag-row.ag-opacity-zero')).toHaveCount(0)
    await expect(page.locator('.ag-row[row-id]')).toHaveCount(1)
    await page.getByRole('button', { name: `打开记录 ${seq}`, exact: true }).click()
    const modal = page.locator('.object-modal')
    await expect(modal).toBeVisible()
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '删除对象', exact: true })
      .click()
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '确认删除', exact: true })
      .click()
    await expect(page.getByRole('alert').filter({ hasText: '当前序号生成器' })).toContainText(
      '当前序号生成器已被有效字段调用，不能删除！',
    )
    expect(sql(`select count(*) from sys_sequence where id=${seq}`)).toBe('1')
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/Z-sequence-bd-1440.png`,
      animations: 'disabled',
    })
  } finally {
    sql(`update sys_column set obtainmanner=${literal(column.obtainmanner)},
      sequencename=${literal(column.sequencename)} where id=${column.id}`)
    sql(`delete from sys_sequence where id=${seq}`)
  }
})
