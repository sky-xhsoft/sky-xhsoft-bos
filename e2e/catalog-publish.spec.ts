import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { execFileSync } from 'node:child_process'
import { revealMenu } from './menu'
import { publishMetadata } from './meta-publish'

async function call(page: Page, path: string, data?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method: data === undefined ? 'GET' : 'PATCH',
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  return response.json()
}
async function openDemo(page: Page) {
  const close = page.getByRole('button', { name: '关闭菜单', exact: true })
  if (await close.isVisible()) await close.click()
  await page.getByRole('button', { name: '客户关系', exact: true }).first().click()
  await revealMenu(page, 'crm_contact')
  await page.locator('aside [data-table="crm_contact"]').last().click()
}
async function shot(page: Page, state: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX-6-${state}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`CX-6 草稿隔离、显式发布与校验失败回退 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const model = await call(page, '/meta/crm_contact')
    const field = model.fields.find((f: { key: string }) => f.key === 'name')
    const original = await call(page, `/data/sys_column/${field.id}`)
    const label = `${original.description}（已发布测试）`
    const database = new URL(process.env.E2E_DATABASE_URL!)
    if (!/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(database.pathname))
      throw new Error('Isolated E2E database required')
    const sql = (statement: string) =>
      execFileSync('psql', [database.href, '-X', '-v', 'ON_ERROR_STOP=1'], {
        input: statement,
        stdio: ['pipe', 'pipe', 'pipe'],
      })
    try {
      await call(page, `/data/sys_column/${field.id}`, {
        description: label,
        _version: original._version,
      })
      await page.reload()
      await openDemo(page)
      await expect(
        page.getByRole('textbox', { name: original.description, exact: true }),
      ).toBeVisible()
      expect(
        (await call(page, '/meta/crm_contact')).fields.find(
          (f: { key: string }) => f.key === 'name',
        ).label,
      ).toBe(original.description)
      await expect(page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ })).toBeVisible()
      await shot(page, 'draft', width)
      await page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ }).click()
      const dialog = page.locator('.arco-modal:visible').last()
      await expect(
        dialog.locator('.command-entries li').filter({
          has: page.getByText(`#${field.id}`, { exact: true }),
        }),
      ).toContainText('crm_contact / NAME')
      await shot(page, 'review', width)
      await dialog.getByRole('button', { name: '校验并重新装载', exact: true }).click()
      await dialog.getByRole('button', { name: '确认重新装载', exact: true }).click()
      await expect(dialog).toContainText('校验通过，已重新装载系统结构')
      await expect(dialog).toContainText('有 0 处未发布的结构修改')
      await expect(
        dialog.getByRole('button', { name: '校验并重新装载', exact: true }),
      ).not.toHaveClass(/arco-btn-loading/)
      await expect(page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ })).toHaveCount(0)
      await shot(page, 'reloaded', width)
      await dialog.locator('.arco-modal-close-btn').click()
      await openDemo(page)
      await expect(page.getByRole('textbox', { name: label, exact: true })).toBeVisible()
      await shot(page, 'published', width)
      // The metadata editor's JSON adapter field is server-owned. This SQL fixture
      // models a bad deployment/admin draft reference without bypassing publication.
      sql(
        `UPDATE sys_column SET xhsky_source=jsonb_set(coalesce(xhsky_source,'{}'::jsonb),'{reference_table}','999999999') WHERE id=${Number(field.id)};`,
      )
      await page.reload()
      await page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ }).click()
      await dialog.getByRole('button', { name: '校验并重新装载', exact: true }).click()
      await dialog.getByRole('button', { name: '确认重新装载', exact: true }).click()
      await expect(dialog.getByRole('alert')).toContainText('引用表不存在')
      await expect(dialog.getByRole('alert')).toContainText('已发布版本保持不变')
      await shot(page, 'rejected', width)
      await dialog.getByRole('button', { name: `打开元数据记录 sys_column #${field.id}` }).click()
      const record = page.locator('.object-modal:visible')
      await expect(record.locator('.object-title')).toContainText(`# ${field.id}`)
      await expect(record.locator('.object-form')).toBeVisible()
      await record
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await openDemo(page)
      await expect(page.getByRole('textbox', { name: label, exact: true })).toBeVisible()
      expect((await call(page, '/meta/sys_column')).name).toBe('sys_column')
    } finally {
      sql(
        `UPDATE sys_column SET xhsky_source=(SELECT e FROM xhsky_meta_published p, LATERAL jsonb_array_elements(p.snapshot->'sys_column') e WHERE (e->>'id')::bigint=${Number(field.id)} ORDER BY p.version DESC LIMIT 1)->'xhsky_source' WHERE id=${Number(field.id)};`,
      )
      const draft = await call(page, `/data/sys_column/${field.id}`)
      await call(page, `/data/sys_column/${field.id}`, {
        description: original.description,
        _version: draft._version,
      })
      await publishMetadata(page)
    }
  })
}

for (const width of [1440, 390]) {
  test(`Q4b3 已退役树定义不能重新发布 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const sql = (statement: string) =>
      execFileSync('psql', [process.env.E2E_DATABASE_URL!, '-X', '-v', 'ON_ERROR_STOP=1'], {
        input: statement,
        stdio: ['pipe', 'pipe', 'pipe'],
      })
    try {
      sql("INSERT INTO sys_table(id,name,isactive) VALUES(171000,'Q4_RETIRED_RENAMED','N')")
      await page.reload()
      await page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ }).click()
      const dialog = page.locator('.arco-modal:visible').last()
      await dialog.getByRole('button', { name: '校验并重新装载', exact: true }).click()
      await dialog.getByRole('button', { name: '确认重新装载', exact: true }).click()
      await expect(dialog.getByRole('alert')).toContainText('此表已退役，不能重新发布')
      await expect(dialog.getByRole('alert')).toContainText('已发布版本保持不变')
      expect((await page.request.get('/api/meta/bb_tree_node')).status()).toBe(404)
      expect((await page.request.get('/api/meta/crm_contact')).status()).toBe(200)
      expect((await page.request.get('/api/meta/q4_test_tree_east')).status()).toBe(200)
      await shot(page, 'q4-retirement-rejected', width)
    } finally {
      sql("DELETE FROM sys_table WHERE id=171000 AND name='Q4_RETIRED_RENAMED' AND isactive='N'")
      await publishMetadata(page)
    }
  })
}

for (const width of [1440, 390]) {
  test(`Q4b10 用户草稿清理后保护联系人并禁止重新发布 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const sql = (statement: string) =>
      execFileSync('psql', [process.env.E2E_DATABASE_URL!, '-X', '-v', 'ON_ERROR_STOP=1'], {
        input: statement,
        stdio: ['pipe', 'pipe', 'pipe'],
      })
    for (const schema of ['public', 'xhsky_meta_runtime']) {
      const result = sql(`SELECT jsonb_build_array(
        (SELECT count(*) FROM ${schema}.sys_table WHERE id IN(1000001,1000002)),
        (SELECT count(*) FROM ${schema}.sys_column WHERE sys_table_id IN(1000001,1000002)),
        -- The CRM package allocates directory ids from 1000001; only the retired draft table's directories count.
        (SELECT count(*) FROM ${schema}.sys_directory WHERE sys_table_id IN(1000001,1000002)),
        (SELECT count(*) FROM ${schema}.sys_tablesql WHERE id=1000003));`)
      expect(result.toString().replace(/\s/g, '')).toContain('[0,0,0,0]')
    }
    const protectedSQL = `SELECT jsonb_build_object(
      'contacts',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM crm_contact t),
      'actions',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM sys_action t),
      'identity',(SELECT to_jsonb(t) FROM sys_table t WHERE lower(name)='crm_contact'));`
    const protectedBefore = sql(protectedSQL).toString()
    try {
      sql("INSERT INTO sys_table(id,name,isactive) VALUES(1000001,'Q4_RETIRED_RENAMED','N')")
      await page.reload()
      await page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ }).click()
      const dialog = page.locator('.arco-modal:visible').last()
      await dialog.getByRole('button', { name: '校验并重新装载', exact: true }).click()
      await dialog.getByRole('button', { name: '确认重新装载', exact: true }).click()
      await expect(dialog.getByRole('alert')).toContainText('此表已退役，不能重新发布')
      await expect(dialog.getByRole('alert')).toContainText('已发布版本保持不变')
      expect((await page.request.get('/api/meta/bb_tree_node')).status()).toBe(404)
      expect((await page.request.get('/api/meta/crm_contact')).status()).toBe(200)
      expect((await page.request.get('/api/meta/q4_test_tree_east')).status()).toBe(200)
      expect((await page.request.get('/api/meta/t_xhskyqa1114ad98')).status()).toBe(404)
      expect((await page.request.get('/api/meta/v_xhskyqa1114ad98')).status()).toBe(404)
      expect(sql(protectedSQL).toString()).toBe(protectedBefore)
      await shot(page, 'q4-user-draft-rejected', width)
    } finally {
      sql("DELETE FROM sys_table WHERE id=1000001 AND name='Q4_RETIRED_RENAMED' AND isactive='N'")
      await publishMetadata(page)
    }
  })
}
