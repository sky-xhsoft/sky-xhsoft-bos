import { publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

function sql(query: string) {
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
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
const literal = (value: string | null) =>
  value === null ? 'NULL' : "'" + value.replaceAll("'", "''") + "'"

test('cfg-a：快捷码打开表，菜单、子系统及动作图标支持配置并安全回退', async ({ page }) => {
  const original = JSON.parse(
    sql(`select json_build_object('alias',t.aliasname,'tableIcon',t.sys_accordion_img,'subIcon',s.iconurl)
 from sys_table t cross join sys_subsystem s where lower(t.name)='sys_table' and s.id=1`),
  )
  const ids: string[] = []
  let originalOptions: { values: Record<string, string> } | undefined
  await page.route('**/cfg-a-icon.svg', (route) =>
    route.fulfill({
      contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="blue"/></svg>',
    }),
  )
  await page.route('**/cfg-a-missing.svg', (route) => route.fulfill({ status: 404, body: '' }))
  try {
    for (const [placement, label] of [
      ['listbutton', 'cfg-a按钮'],
      ['listmenuitem', 'cfg-a菜单动作'],
    ])
      ids.push(
        sql(`insert into sys_action(name,description,priority,sys_table_id,displaytype,actiontype,scripts,saveobj,isactive)
 values(${literal('CFG_A_' + placement)},${literal(label!)},999,10010,${literal(placement!)},'url','table:sys_table','none','Y') returning id`),
      )
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()

    for (const value of ['/cfg-a-icon.svg', '', 'javascript:alert(1)', '/cfg-a-missing.svg']) {
      const show = value === '/cfg-a-icon.svg'
      sql(`update sys_table set aliasname='CfgQuick',sys_accordion_img=${literal(value)} where lower(name)='sys_table';
 update sys_subsystem set iconurl=${literal(value)} where id=1;
 update sys_action set iconurl=${literal(value)} where id in (${ids.join(',')})`)
      await page.reload()
      const search = page.getByRole('textbox', { name: '查找菜单', exact: true })
      await expect(search).toBeVisible()
      const topIcon = page.locator('.module-nav [data-subsystem="1"]')
      await expect(topIcon).toHaveCount(show ? 1 : 0)
      if (show) {
        await expect(topIcon).toHaveCSS('width', '20px')
        await expect(topIcon).toHaveCSS('height', '20px')
      }
      await search.fill('cFgQu')
      const result = page.locator('nav[aria-label="菜单搜索结果"] [data-table="sys_table"]')
      await expect(result).toBeVisible()
      await expect(result.locator('img')).toHaveCount(show ? 1 : 0)
      await search.fill('CFGQUICK')
      await expect(result).toBeVisible()
      await result.click()
      await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
      const bar = page.locator('.workspace .b-action-bar').first()
      const button = bar.getByRole('button', { name: 'cfg-a按钮', exact: true })
      await expect(button).toBeEnabled()
      await expect(button.locator('img')).toHaveCount(show ? 1 : 0)
      // SYS_ACTION menu items are in 更多 (2026-11-14).
      await page
        .locator('.workspace')
        .getByRole('button', { name: '更多操作', exact: true })
        .first()
        .hover()
      const option = page
        .locator('.arco-dropdown-option:visible')
        .filter({ hasText: 'cfg-a菜单动作' })
      await expect(option).toBeVisible()
      await expect(option.locator('img')).toHaveCount(show ? 1 : 0)
      await page.keyboard.press('Escape')
      await search.fill('')
      await revealMenu(page, 'sys_table')
      const leaf = page.locator('aside [data-table="sys_table"]').last()
      await expect(leaf.locator('img')).toHaveCount(show ? 1 : 0)
      if (!show) await expect(leaf).toContainText('▤')
    }
    // The tree-menu preference renders the same configured table image.
    sql(`update sys_table set sys_accordion_img='/cfg-a-icon.svg' where lower(name)='sys_table'`)
    const me = await (await page.request.get('/api/me')).json()
    const options = await (await page.request.get('/api/c/me/options')).json()
    originalOptions = options
    const changed = await page.request.patch('/api/c/me/options', {
      data: { version: options.version, values: { ...options.values, ISTREE: 'Y' } },
      headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
    })
    expect(changed.ok(), await changed.text()).toBeTruthy()
    await page.reload()
    await expect(page.locator('.c-tree-menu')).toBeVisible()
    await revealMenu(page, 'sys_table')
    await expect(page.locator('.c-tree-menu [data-table="sys_table"] img')).toHaveCount(1)
  } finally {
    if (originalOptions) {
      const me = await (await page.request.get('/api/me')).json()
      const current = await (await page.request.get('/api/c/me/options')).json()
      const restored = await page.request.patch('/api/c/me/options', {
        data: { version: current.version, values: originalOptions.values },
        headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
      })
      expect(restored.ok(), await restored.text()).toBeTruthy()
    }
    sql(`delete from sys_action where id in (${ids.length ? ids.join(',') : '0'});
 update sys_table set aliasname=${literal(original.alias)},sys_accordion_img=${literal(original.tableIcon)} where lower(name)='sys_table';
 update sys_subsystem set iconurl=${literal(original.subIcon)} where id=1`)
  }
})
