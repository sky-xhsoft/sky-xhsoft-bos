import {
  test,
  expect,
  type Locator,
  type Page,
} from '../web/node_modules/@playwright/test/index.mjs'
import { readFile } from 'node:fs/promises'
import { clickMenu } from './menu'
import { publishMetadata } from './meta-publish'

async function call(page: Page, method: string, path: string, data?: unknown) {
  const { csrf } = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  return response.json()
}

const dialogSelector = '.system-command-modal:visible'
async function shot(page: Page, state: string, focus?: Locator, task = 'CX-10') {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    if (focus) await focus.scrollIntoViewIfNeeded()
    await expect
      .poll(() =>
        page.evaluate((selector) => {
          const modal = document.querySelector(selector)
          const body = modal?.querySelector('.arco-modal-body')
          return (
            document.documentElement.scrollWidth <= innerWidth &&
            (!modal ||
              (modal.getBoundingClientRect().left > 0 &&
                modal.getBoundingClientRect().right < innerWidth &&
                Math.abs(
                  (modal.getBoundingClientRect().top + modal.getBoundingClientRect().bottom) / 2 -
                    innerHeight / 2,
                ) <= 2)) &&
            (!body || body.scrollWidth <= body.clientWidth + 1)
          )
        }, '.system-command-modal'),
      )
      .toBe(true)
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/${task}-${state}-${width}.png`,
      fullPage: !focus,
      animations: 'disabled',
    })
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}

test('CX-12 页面绑定草稿、通用列表和定制页面', async ({ page }) => {
  test.setTimeout(180000)
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()

  // Since 1037 the custom page is a UI binding of the form (slot "page"); the table URL is legacy.
  const bindings = '/forms/10009/ui-bindings'
  const metadata = '/meta/sys_syscommand'
  const original = 'page:system-commands'
  const commands = page.getByRole('region', { name: '系统命令列表' })
  const grid = page.locator('main .data-page-base .list-grid')
  type Binding = {
    id: number
    slot: string
    component_key: string
    priority: number
    props: unknown
    isactive: string
    version: string
  }
  const pageBinding = async () =>
    ((await call(page, 'GET', bindings)).bindings as Binding[]).find(
      (b) => b.slot === 'page' && b.component_key === original,
    )!
  async function setPageBinding(active: 'Y' | 'N') {
    const b = await pageBinding()
    await call(page, 'PUT', bindings, {
      id: b.id,
      slot: b.slot,
      component_key: b.component_key,
      priority: b.priority,
      props: b.props,
      isactive: active,
      version: b.version,
    })
  }
  const notice = page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ })
  const openMenu = async (name: string) => {
    await clickMenu(page, name)
  }
  async function reloadSchema() {
    await notice.click()
    const dialog = page.locator('.arco-modal:visible').last()
    await dialog.getByRole('button', { name: '校验并重新装载', exact: true }).click()
    await dialog.getByRole('button', { name: '确认重新装载', exact: true }).click()
    await expect(dialog).toContainText('校验通过，已重新装载系统结构')
    await dialog.locator('.arco-modal-close-btn').click()
  }

  const table = '/data/sys_table/10009'
  const record = await call(page, 'GET', table)
  try {
    expect((await pageBinding()).isactive).toBe('Y')
    await expect.poll(async () => (await call(page, 'GET', metadata)).page).toBe(original)
    await openMenu('sys_syscommand')
    await expect(commands.locator('[data-command]')).toHaveCount(4)
    await expect(grid).toHaveCount(0)

    // I4a: with an empty url the page still comes from the enabled page binding.
    await call(page, 'PATCH', table, { url: null, _version: record._version })
    await page.reload()
    await openMenu('sys_syscommand')
    await expect(commands.locator('[data-command]')).toHaveCount(4)
    await reloadSchema()
    expect((await call(page, 'GET', metadata)).page).toBe(original)
    await expect(commands.locator('[data-command]')).toHaveCount(4)
    await expect(grid).toHaveCount(0)

    expect((await pageBinding()).isactive).toBe('Y')
    await setPageBinding('N')
    // The draft binding is invisible until the schema is reloaded.
    expect((await pageBinding()).isactive).toBe('N')
    expect((await call(page, 'GET', metadata)).page).toBe(original)

    // APIRequestContext does not deliver the draft-saved event to the app.
    await page.reload()
    await openMenu('sys_syscommand')
    await expect(commands.locator('[data-command]')).toHaveCount(4)
    await reloadSchema()
    await expect(commands).toHaveCount(0)
    await expect(grid).toBeVisible()
    await expect(grid.getByText('导出数据结构', { exact: true })).toBeVisible()
    expect((await call(page, 'GET', metadata)).page).toBeUndefined()
    await shot(page, 'generic-list', undefined, 'CX-12')

    // Exercise the renderer with a stale declaration and real authorized rows.
    await page.route('**/api/data/sys_syscommand?**', async (route) => {
      if (new URL(route.request().url()).searchParams.get('screen') !== '1') return route.continue()
      const response = await route.fetch()
      const screen = await response.json()
      screen.model.page = 'page:missing'
      await route.fulfill({ response, json: screen })
    })
    await openMenu('sys_table')
    await openMenu('sys_syscommand')
    // A worker-delivered notification may also be on screen; target the page notice.
    await expect(page.getByRole('alert').filter({ hasText: '未知的定制页面标识' })).toContainText(
      '未知的定制页面标识 page:missing',
    )
    await expect(grid.getByText('导出数据结构', { exact: true })).toBeVisible()
    await page.unroute('**/api/data/sys_syscommand?**')

    await setPageBinding('Y')
    expect((await call(page, 'GET', metadata)).page).toBeUndefined()
    await page.reload()
    await openMenu('sys_syscommand')
    await expect(grid).toBeVisible()
    await reloadSchema()
    await expect(commands.locator('[data-command]')).toHaveCount(4)
    await expect(grid).toHaveCount(0)
    expect((await call(page, 'GET', metadata)).page).toBe(original)
    await shot(page, 'system-commands', undefined, 'CX-12')
  } finally {
    if ((await pageBinding()).isactive !== 'Y') await setPageBinding('Y')
    const draft = await call(page, 'GET', table)
    await call(page, 'PATCH', table, { url: record.url, _version: draft._version })
    await publishMetadata(page)
  }
})

test('CX-10 四条系统命令、草稿发布、会话撤销和审计', async ({ page, browser }) => {
  test.setTimeout(160000)
  const pageErrors: string[] = []
  page.on('pageerror', (error) => pageErrors.push(error.message))
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await clickMenu(page, 'sys_syscommand')

  const list = page.getByRole('region', { name: '系统命令列表' })
  const names = ['RELOAD_SCHEMA', 'LOGINUSER_LIST', 'WIKI', 'EXPORT_SCHEMA']
  await expect(list.locator('[data-command]')).toHaveCount(names.length)
  for (const name of names) await expect(list.locator(`[data-command="${name}"]`)).toBeVisible()
  await expect(list.getByText('可用', { exact: true })).toHaveCount(3)
  await expect(list.getByText('仅查看', { exact: true })).toHaveCount(1)
  await shot(page, 'list')

  const dialog = page.locator(dialogSelector)
  const close = () => dialog.getByRole('button', { name: '关闭', exact: true }).click()
  const open = async (name: string) => {
    await list.locator(`[data-command="${name}"]`).getByRole('button').click()
    await expect(dialog).toContainText(name)
  }
  const button = (name: string) => dialog.getByRole('button', { name, exact: true })
  const audit = dialog.locator('.command-audit')
  const showAudit = async () => {
    await dialog.getByText('最近执行记录', { exact: true }).click()
    await expect(audit.getByText('成功', { exact: true }).first()).toBeVisible()
  }

  const { csrf } = await (await page.request.get('/api/me')).json()
  for (const command of [
    'WEBSQL',
    'SHELL',
    'CHANGE_STATUS',
    'I_INVOICE_ETL',
    'IMPORT_SCHEMA',
    'XH_EMP',
  ]) {
    const endpoint = `/api/b/commands/${command}`
    expect((await page.request.get(endpoint)).status()).toBe(404)
    expect(
      (await page.request.post(endpoint, { data: {}, headers: { 'X-XHSKY-CSRF': csrf } })).status(),
    ).toBe(404)
    expect((await page.request.get(endpoint + '/audit')).status()).toBe(404)
  }

  await open('WIKI')
  await expect(dialog.getByRole('navigation', { name: '帮助目录' })).toBeVisible()
  const help = dialog.getByRole('textbox', { name: '搜索帮助' })
  await help.fill('草稿')
  await expect(dialog.getByRole('heading', { name: '元数据草稿与发布' })).toBeVisible()
  await expect(dialog.getByRole('heading', { name: '在线用户与会话' })).toHaveCount(0)
  await shot(page, 'wiki', help)
  await showAudit()
  await close()

  await open('EXPORT_SCHEMA')
  await dialog.getByText('限定导出范围').click()
  await dialog.getByPlaceholder('例如 SYS_TABLE').fill('sys_accordion')
  await shot(page, 'export', button('下载已发布元数据快照'))
  const download = page.waitForEvent('download')
  await button('下载已发布元数据快照').click()
  const file = await download
  expect(file.suggestedFilename()).toBe('xhsky-published-metadata.json')
  const snapshot = JSON.parse(await readFile((await file.path())!, 'utf8'))
  expect(snapshot.tables.map((table: { name: string }) => table.name)).toEqual(['sys_accordion'])
  await showAudit()
  await close()

  const model = await call(page, 'GET', '/meta/sys_accordion')
  const path = `/data/sys_table/${model.id}`
  const original = await call(page, 'GET', path)
  const name = `${original.description}（CX10 发布测试）`
  try {
    await call(page, 'PATCH', path, { description: name, _version: original._version })
    expect((await call(page, 'GET', '/meta/sys_accordion')).label).toBe(model.label)

    await open('RELOAD_SCHEMA')
    await expect(dialog.getByRole('heading', { name: /有 [1-9]\d* 处未发布/ })).toBeVisible()
    await expect(dialog.getByLabel('待发布变更摘要')).toContainText('表')
    await shot(page, 'publication', button('校验并重新装载'))
    await button('校验并重新装载').click()
    await button('确认重新装载').click()
    await expect(dialog.getByText('校验通过，已重新装载系统结构')).toBeVisible()
    expect((await call(page, 'GET', '/meta/sys_accordion')).label).toBe(name)
    await dialog.getByText(/^发布历史/).click()
    const latestPublication = dialog
      .getByRole('group')
      .filter({ hasText: '发布历史' })
      .getByRole('listitem')
      .first()
    await expect(latestPublication).toContainText('表 1 项')
    await showAudit()
    await shot(page, 'audit', audit.getByText('成功', { exact: true }).first())
    await close()
  } finally {
    const draft = await call(page, 'GET', path)
    await call(page, 'PATCH', path, { description: original.description, _version: draft._version })
    await publishMetadata(page)
  }

  const user = `cx9_online_${Date.now()}`
  const password = 'CX9-session-test-2026'
  const record = await call(page, 'POST', '/data/sys_users', {
    name: user,
    truename: 'CX9 在线用户',
    email: `${user}@example.test`,
  })
  await call(page, 'POST', `/b/users/${record.id}/password`, { password, confirm: password })
  const target = await browser.newContext({ baseURL: new URL(page.url()).origin })
  try {
    const loggedIn = await target.request.post('/api/login', { data: { username: user, password } })
    expect(loggedIn.ok(), await loggedIn.text()).toBeTruthy()
    await open('LOGINUSER_LIST')
    const search = dialog.getByRole('textbox', { name: '搜索在线用户' })
    await search.fill(user)
    await button('搜索').click()
    await expect(dialog.locator('.command-user-list > li')).toHaveCount(1)
    await expect(dialog.getByText(user, { exact: true })).toBeVisible()
    await expect(dialog.getByText('最近活动', { exact: true })).toBeVisible()
    await shot(page, 'online', search)
    await dialog.getByRole('button', { name: `强制下线 ${user}`, exact: true }).click()
    await shot(page, 'revoke', button('确认强制下线'))
    await button('确认强制下线').click()
    await expect(dialog.getByText(`已撤销 ${user} 的 1 个会话`)).toBeVisible()
    expect((await target.request.get('/api/me')).status()).toBe(401)
    await expect(dialog.getByText('没有符合条件的在线用户')).toBeVisible()
    await button('刷新').click()
    await showAudit()
    await expect(audit).toContainText('撤销会话 1')
    await close()
    await expect(list.locator('[data-command="LOGINUSER_LIST"]')).toContainText('成功')
  } finally {
    await target.close()
    await call(page, 'PUT', `/b/sys_users/${record.id}/active`, { active: false })
  }
  expect(pageErrors).toEqual([])
})
