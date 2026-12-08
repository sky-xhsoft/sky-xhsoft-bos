import { dismissNotifications } from './screenshot'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { e2eSQL, publishMetadata } from './meta-publish'
import { revealMenu } from './menu'

async function call(page: Page, path: string, data?: unknown, status = 200) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method: data ? 'POST' : 'GET',
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.status(), await response.text()).toBe(status)
  return response.json()
}

async function shot(page: Page, scene: string, width: number) {
  await dismissNotifications(page)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX3-7-${scene}-${width}.png`,
    animations: 'disabled',
  })
}

for (const width of [1440, 390]) {
  test(`CX3-7 表SQL生成、取消确认、执行建表和补列 ${width}`, async ({ page }) => {
    test.setTimeout(150000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()

    const table = `t_t1_form_sql_${width}`
    const { id } = await call(
      page,
      '/data/sys_table',
      {
        name: table,
        description: 'T1 表SQL验证',
        sys_tablecategory_id: 100,
        mask: 'AMQ',
      },
      201,
    )
    const statePath = `/forms/${id}/table-sql`
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    const addField = (field: string, label: string) =>
      call(
        page,
        `/data/sys_column?parent_table=sys_table&parent_id=${id}`,
        {
          dbname: field,
          description: label,
          coltype: 'VARCHAR2(20)',
          show_comments: 'N',
          mask: '1111111111',
          obtainmanner: 'byPage',
        },
        201,
      )

    try {
      await addField('review_value', '核对值')
      const initial = await call(page, statePath)
      expect(initial.state, initial.definition_error).toBe('table_missing')
      await page.getByRole('button', { name: '系统管理', exact: true }).first().click()
      await revealMenu(page, 'sys_table')
      await page.locator('aside [data-table="sys_table"]').last().click()
      const finder = page.locator('.query-card')
      const toggle = finder.locator('.query-toggle')
      await expect(toggle).toBeVisible()
      if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
      await finder.getByRole('textbox', { name: '名称', exact: true }).fill(table)
      await page.getByRole('button', { name: '查找', exact: true }).click()

      const object = page.locator('.record-modal:visible')
      const form = object.locator('.table-sql-child:visible')
      const openForm = async () => {
        await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
        await object.locator('.object-sections').getByRole('tab', { name: /表SQL/ }).click()
        await expect(form).toHaveAttribute('aria-busy', 'false')
      }
      await openForm()
      await expect(form).toContainText('数据库中还没有表')
      await form.getByRole('button', { name: '生成建表语句', exact: true }).click()
      await expect(form).toContainText('已按当前定义生成建表语句')
      const ready = await call(page, statePath)
      expect(ready.sql_create).toContain(`CREATE TABLE "public"."${table}"`)
      expect(ready.sql_create).toContain('PRIMARY KEY ("id")')
      expect(ready.sql_create).toContain('"review_value" character varying(20)')
      await shot(page, 'draft', width)

      const confirm = page.locator('.arco-modal:visible').filter({ hasText: '确认执行语句' })
      const executeCreate = form.getByRole('button', { name: '执行建表语句', exact: true })
      await executeCreate.click()
      await expect(confirm.locator('pre')).toHaveJSProperty('textContent', ready.sql_create)
      await confirm.getByRole('button', { name: '取消', exact: true }).click()
      await expect(confirm).toBeHidden()
      expect((await call(page, statePath)).state).toBe('ready')
      await executeCreate.click()
      await confirm.getByRole('button', { name: '确认执行', exact: true }).click()
      await expect(form).toContainText('执行成功（1 条）')
      expect((await call(page, statePath)).menu_conditions.published).toBe(false)
      await publishMetadata(page)
      expect((await call(page, statePath)).menu_conditions.published).toBe(true)
      expect(JSON.stringify(await call(page, '/menu'))).toContain(table)

      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(object).toBeHidden()
      await addField('followup_value', '补充值')
      await openForm()
      await expect(form).toContainText('缺少 1 列')
      await expect(form).toContainText('FOLLOWUP_VALUE（补充值）')
      await form.getByRole('button', { name: '重新生成补列语句', exact: true }).click()
      const executeAlter = form.getByRole('button', { name: '执行补列语句', exact: true })
      await executeAlter.click()
      await expect(confirm.locator('pre')).toContainText('ADD COLUMN "followup_value"')
      await confirm.getByRole('button', { name: '确认执行', exact: true }).click()
      await expect(form).toContainText('执行成功（1 条）')
      await publishMetadata(page)
      const model = await call(page, `/meta/${table}`)
      expect(model.fields.map((field: { key: string }) => field.key)).toContain('followup_value')
      await shot(page, 'in-sync', width)
      expect(errors).toEqual([])
    } finally {
      e2eSQL(`
        SELECT id FROM b_policy_state WHERE id=1 FOR UPDATE;
        CREATE TEMP TABLE t1_form_cleanup AS
          SELECT id,sys_directory_id FROM sys_table WHERE id=${Number(id)};
        DELETE FROM b_groupperm WHERE sys_directory_id IN (SELECT sys_directory_id FROM t1_form_cleanup);
        DELETE FROM sys_column WHERE sys_table_id IN (SELECT id FROM t1_form_cleanup);
        DELETE FROM sys_table WHERE id IN (SELECT id FROM t1_form_cleanup);
        DELETE FROM sys_directory WHERE id IN (SELECT sys_directory_id FROM t1_form_cleanup);
        DROP TABLE IF EXISTS public.${table};
      `)
    }
  })
}
