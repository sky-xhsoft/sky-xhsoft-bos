import { publishConfigurationChange } from './meta-publish'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
async function call(page: Page, path: string, body?: unknown, method = body ? 'POST' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function menu(page: Page, table: string) {
  await page
    .getByRole('button', {
      name: '系统管理',
      exact: true,
    })
    .click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function shot(page: Page, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBe(0)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${verify}/W-B-${name}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`W B 页面与收藏通用模板 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    const rank = Date.now()
    const favoriteName = 'W B 收藏' + width + '-' + Date.now().toString(36)
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/')
    await expect(page.getByRole('heading', { name: '登录工作空间' })).toBeVisible()
    await shot(page, '01-login', width)
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.locator('.arco-checkbox').filter({ hasText: '记住用户名' }).click()
    await expect(page.getByLabel('记住用户名')).toBeChecked()
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页' })).toBeVisible()
    expect(await page.evaluate(() => localStorage.getItem('xhsky-username'))).toBe('admin')
    await shot(page, '02-home', width)
    await page.evaluate(async () => {
      const path = '/src/components/common/messages.ts'
      const { Message } = await import(path)
      Message.info('通知1')
      Message.info('通知2')
      Message.success('保存成功')
      Message.warning('待处理')
      Message.error('演示错误')
    })
    await expect(page.locator('.arco-message:visible')).toHaveCount(3)
    await expect(page.locator('.arco-message:visible')).toHaveText([
      '保存成功',
      '待处理',
      '演示错误',
    ])
    await page.screenshot({
      path: `${verify}/W-B-common-messages-${width}.png`,
      animations: 'disabled',
    })
    await expect(page.locator('.arco-message:visible')).toHaveCount(0)

    await menu(page, 'sys_table')
    await expect(page.locator('.ag-row')).toHaveCount(20)
    await page.locator('.ag-row .ag-selection-checkbox').first().click()
    await expect(page.locator('.selected-count')).toHaveText('已选 1 条')
    if (width === 1440) {
      const boxes = await page
        .locator(
          '.template-toolbar .toolbar-query-actions, .template-toolbar .toolbar-record-actions',
        )
        .evaluateAll((nodes) => nodes.map((n) => n.getBoundingClientRect().top))
      expect(Math.abs(boxes[0]! - boxes[1]!)).toBeLessThan(2)
    }
    await shot(page, '03-list', width)
    const editMode = page.getByRole('switch', {
      name: '编辑模式',
      exact: true,
    })
    await editMode.click()
    await expect(editMode).toBeChecked()
    const inline = page.locator('.inline-cell-input').first()
    await inline.fill('W 未保存示例')
    await expect(page.locator('.ag-cell.cell-modified')).not.toHaveCount(0)
    await shot(page, '03-edit', width)
    await page.getByRole('button', { name: '取消修改', exact: true }).click()
    await expect(page.locator('.ag-cell.cell-modified')).toHaveCount(0)
    await editMode.click()
    await expect(editMode).not.toBeChecked()

    await page
      .locator('.query-field')
      .filter({ hasText: '显示名称' })
      .getByRole('textbox')
      .fill('W不会存在的数据')
    await page.locator('.grid-card').getByRole('button', { name: '查找', exact: true }).click()
    await expect(page.locator('.grid-empty')).toContainText('暂无数据')
    await shot(page, '03-empty', width)
    await page.locator('.grid-empty').getByRole('button', { name: '清除过滤' }).click()
    await expect(page.locator('.ag-row')).toHaveCount(20)
    // 报表中心 and its report pages were cancelled (2026-11-14).
    const source = await call(page, '/data/sys_dw_tools', {
      name: 'W B 来源' + width,
      sys_dw_link: '/assets/f-download.svg',
    })
    const created: [string, number][] = [['sys_dw_tools', source.id]]
    try {
      const meta = await call(page, '/meta/sys_dw_tools')
      const data = await call(page, '/data/sys_listdataconf', {
        name: 'W B 门户数据' + width,
        sys_table_id: meta.id,
        mainurl: '/object?table=sys_dw_tools&id=@ID@',
        maintarget: '_self',
        columnmasks: '8',
        filter: JSON.stringify({ name: 'W B 来源' + width }),
        orderbyasc: 'Y',
      })
      created.push(['sys_listdataconf', data.id])
      const ui = await call(page, '/data/sys_listuiconf', {
        name: 'W B 门户样式' + width,
        liststyle: 'TABLE',
        morestyle: 'BAR',
        columncount: 1,
        columnlengths: '80',
        pagesize: 10,
        showtitle: 'Y',
        searchbox: 'TOP',
      })
      created.push(['sys_listuiconf', ui.id])
      const object = await call(page, '/data/sys_objuiconf', {
        name: 'W B 门户对象' + width,
        tableparamname: 'table',
        pkparamname: 'id',
        cols: 4,
        defaultaction: 'VIEW',
      })
      created.push(['sys_objuiconf', object.id])
      const portal = await call(page, '/data/sys_portal', {
        name: 'W B 门户' + width,
        title: '业务工具',
        dataconf_id: data.id,
        listuiconf_id: ui.id,
        objuiconf_id: object.id,
      })
      created.push(['sys_portal', portal.id])
      await menu(page, 'sys_portal')
      const portalSelect = page.getByLabel('门户组件', { exact: true })
      await expect(portalSelect.locator('input')).toBeEnabled()
      await portalSelect.click()
      await page
        .locator('.arco-select-option:visible')
        // The selector lists portal titles (the CRM portal shows as 我的待办).
        .filter({ hasText: '业务工具' })
        .click()
      await expect(page.locator('.portal-title')).toHaveText('业务工具')
      await expect(page.locator('.portal-table tbody tr')).toHaveCount(1)
      await shot(page, '06-portal', width)
      await menu(page, 'sys_dw_tools')
      await expect(page.getByRole('region', { name: '可用下载工具' })).toContainText(
        'W B 来源' + width,
      )
      await expect(page.locator('aside.sidebar [data-table="f_clobs"]')).toHaveCount(0)
      await shot(page, '07-tools', width)
      await menu(page, 'u_favorite')
      await expect(page.locator('.data-page .favorites-page')).toBeVisible()
      await page.getByRole('button', { name: '新增', exact: true }).click()
      const modal = page.locator('.object-modal')
      await modal.getByLabel('菜单名称', { exact: true }).fill(favoriteName)
      await modal.getByLabel('菜单链接', { exact: true }).fill('https://example.test/w')
      await modal.getByRole('spinbutton', { name: /菜单排序/ }).fill(String(rank))
      await modal.getByRole('button', { name: '关闭', exact: true }).click()
      const confirm = page.locator('.arco-modal-simple')
      await expect(confirm).toContainText('放弃未保存的修改')
      await expect
        .poll(async () => (await confirm.locator('.arco-modal-header').boundingBox())!.height)
        .toBe(40)
      const footerBox = (await confirm.locator('.arco-modal-footer').boundingBox())!
      const primaryBox = (await confirm
        .getByRole('button', { name: '放弃修改', exact: true })
        .boundingBox())!
      expect(
        Math.abs(footerBox.x + footerBox.width - primaryBox.x - primaryBox.width - 8),
      ).toBeLessThanOrEqual(1)
      await shot(page, 'common-dirty', width)
      await confirm.getByRole('button', { name: '继续编辑' }).click()
      await modal.getByRole('button', { name: '保存', exact: true }).click()
      await expect(modal.locator('.dirty-state')).toHaveCount(0)
      await modal.getByRole('button', { name: '关闭', exact: true }).click()
      await page.getByRole('textbox', { name: '搜索名称或链接' }).fill(favoriteName)
      await page.getByRole('textbox', { name: '搜索名称或链接' }).press('Enter')
      await expect(page.locator('.favorite-scroll tbody tr')).toHaveCount(1)
      await shot(page, '08-favorites', width)
      await page.locator('.favorite-scroll tbody tr').getByRole('button', { name: '修改' }).click()
      await expect(modal.getByLabel('菜单名称', { exact: true })).toHaveValue(favoriteName)
      await shot(page, '08-object', width)
      await modal.getByRole('button', { name: '关闭', exact: true }).click()
      await call(page, '/favorites/manage?kind=link', {
        name: favoriteName + ' 第二项',
        link: 'https://example.test/w2',
        target: '_self',
        active: true,
        order: rank + 1,
      })
      await page.getByRole('button', { name: '刷新', exact: true }).click()
      await expect(page.locator('.favorite-scroll tbody tr')).toHaveCount(2)
      const names = page
        .locator('.favorite-scroll tbody tr td')
        .filter({ has: page.locator('[draggable]') })
      await page.locator('.favorite-scroll tbody tr').first().locator('.arco-checkbox').click()
      await expect(
        page.locator('.favorite-scroll tbody tr').first().getByRole('checkbox'),
      ).toBeChecked()
      await page.getByRole('button', { name: '下移', exact: true }).click()
      await expect(names.first()).toHaveText(favoriteName + ' 第二项')
      await page
        .locator('.favorite-scroll [draggable="true"]')
        .first()
        .dragTo(page.locator('.favorite-scroll [draggable="true"]').last())
      await expect(names.first()).toHaveText(favoriteName)
      const favorites = page.getByTestId('favorite-template-list')
      await favorites.locator('[data-field="type"] [aria-label="类型"]').click()
      await page
        .locator('.arco-select-option:visible')
        .filter({ hasText: /^文件$/ })
        .click()
      await favorites.getByRole('button', { name: '查找', exact: true }).click()
      await expect(page.locator('.favorite-scroll tbody [draggable]')).toHaveCount(0)
      await expect(
        page.locator('.favorite-scroll tbody').getByRole('button', { name: '修改', exact: true }),
      ).toHaveCount(0)
      await expect(page.locator('.favorite-scroll')).toContainText('暂无数据')
    } finally {
      const rows = await call(page, '/favorites/manage?kind=link')
      for (const favorite of rows.filter(
        (r: { name: string; id: number }) =>
          r.name === favoriteName || r.name === favoriteName + ' 第二项',
      ))
        await call(page, '/favorites/manage?kind=link', {
          id: favorite.id,
          version: favorite.version,
          delete: true,
        })
      for (const [table, id] of created.reverse())
        await call(page, `/data/${table}/${id}`, undefined, 'DELETE')
    }
  })
}
