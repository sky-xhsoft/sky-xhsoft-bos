import { publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
async function login(page: Page, width: number) {
  await page.setViewportSize({ width, height: 900 })
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页' })).toBeVisible()
}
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
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function capture(page: Page, modal: Locator, name: string, width: number) {
  await expect(modal).toBeVisible()
  await expect(modal).not.toHaveClass(/zoom-modal-enter-active/)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await expect(modal.locator('.arco-modal-title')).toHaveCSS('justify-content', 'flex-start')
  const box = (await modal.boundingBox())!
  expect((await modal.locator('.arco-modal-header').boundingBox())!.height).toBe(40)
  const footer = (await modal.locator(':scope > .arco-modal-footer').boundingBox())!
  expect(footer.y + footer.height).toBeLessThanOrEqual(box.y + box.height)
  await expect(modal.locator(':scope > .arco-modal-footer')).toBeInViewport()
  if (width === 390) expect(box).toEqual({ x: 0, y: 0, width: 390, height: 900 })
  else expect(box.height).toBeLessThanOrEqual(810)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBe(0)
  await page.screenshot({
    path: `${verify}/W-C-${name}-${width}.png`,
    animations: 'disabled',
  })
}
async function retain(page: Page, width: number, screenshot = false) {
  const confirmation = page.locator('.arco-modal-simple')
  await expect(confirmation).toContainText('放弃未保存的修改？')
  await expect(confirmation.getByRole('button', { name: '放弃修改', exact: true })).toHaveClass(
    /arco-btn-status-danger/,
  )
  if (screenshot) await capture(page, confirmation, 'confirm', width)
  await confirmation.getByRole('button', { name: '继续编辑', exact: true }).click()
  await expect(confirmation).toHaveCount(0)
}
async function discard(page: Page) {
  const confirmation = page.locator('.arco-modal-simple')
  await expect(confirmation).toContainText('放弃未保存的修改？')
  await confirmation.getByRole('button', { name: '放弃修改', exact: true }).click()
  await expect(confirmation).toHaveCount(0)
}
// Rare parameter/result states are explicit UI fixtures. Existing B/C/F suites
// retain real handler, permission, idempotency and worker assertions.
async function mount(
  page: Page,
  component: string,
  props: Record<string, unknown>,
  guarded = false,
) {
  await page.evaluate(
    async ({ component, props, guarded }) => {
      // The Vue module the running app loaded (its URL depends on Vite's cache directory);
      // importing another copy would mount with a second Vue instance.
      const vuePath =
        performance
          .getEntriesByType('resource')
          .map((entry) => entry.name)
          .find((name) => /\/deps\/vue\.js(\?|$)/.test(name)) ?? '/node_modules/.vite/deps/vue.js'
      const { createApp, h } = await import(vuePath)
      const { default: Component } = await import('/src/' + component)
      document.querySelector<HTMLElement>('#app')!.style.display = 'none'
      const previous = document.getElementById('w-dialog-fixture') as
        (HTMLElement & { __vue_app__?: { unmount: () => void } }) | null
      previous?.__vue_app__?.unmount()
      previous?.remove()
      const host = document.createElement('div')
      host.id = 'w-dialog-fixture'
      document.body.append(host)
      const scopePath = '/src/components/common/closeScope.ts'
      const { useCloseScope } = await import(scopePath)
      const finish = () => {
        app.unmount()
        host.dataset.closed = 'yes'
      }
      const app = createApp({
        setup() {
          const scope = useCloseScope(
            () => false,
            () => false,
          )
          return () =>
            h('div', [
              guarded
                ? h('button', { onClick: () => scope.requestClose(finish) }, '关闭容器')
                : null,
              h(Component, {
                ...props,
                ...(Component.emits?.includes('close') ? { onClose: finish } : {}),
              }),
            ])
        },
      })
      const existing = (
        document.querySelector('#app') as HTMLElement & {
          __vue_app__: {
            _context: { components: Record<string, unknown> }
            config: { globalProperties: Record<string, unknown> }
          }
        }
      ).__vue_app__
      Object.assign(app._context.components, existing._context.components)
      Object.assign(app.config.globalProperties, existing.config.globalProperties)
      app.mount(host)
    },
    { component, props, guarded },
  )
}
for (const width of [1440, 390]) {
  test(`W 收尾：动作参数取消、失败、忙碌与成功 ${width}`, async ({ page }) => {
    await login(page, width)
    const action = {
      id: 170099,
      name: 'W参数动作',
      label: 'W参数动作',
      placement: 'listbutton',
      save: 'none',
      comments: '',
      target: '',
      enabled: true,
      reason: '',
      parameters: [{ key: 'value', label: '说明', required: true }],
    }
    await page.route('**/api/b/actions/w_dialog_fixture', (route) =>
      route.fulfill({ json: [action] }),
    )
    let executions = 0
    let release!: () => void
    await page.route('**/api/b/actions/w_dialog_fixture/170099/execute', async (route) => {
      executions++
      expect(route.request().postDataJSON().parameters).toEqual({
        value: '保留参数',
      })
      if (executions === 1)
        await route.fulfill({
          status: 422,
          json: { error: '参数执行失败示例' },
        })
      else {
        await new Promise<void>((resolve) => {
          release = resolve
        })
        await route.fulfill({ json: { code: 0, message: '动作已执行' } })
      }
    })
    await mount(page, 'modules/catalog/ActionBar.vue', {
      table: 'w_dialog_fixture',
      placements: ['listbutton'],
    })
    await page.getByRole('button', { name: 'W参数动作', exact: true }).click()
    const modal = page.locator('.b-action-parameters')
    await modal.locator('input').fill('保留参数')
    await capture(page, modal, 'action-parameters', width)
    await modal.getByRole('button', { name: '取消', exact: true }).click()
    await retain(page, width, true)
    await expect(modal.locator('input')).toHaveValue('保留参数')
    expect(executions).toBe(0)
    await modal.locator('.arco-modal-close-btn').click()
    await discard(page)
    await expect(modal).toBeHidden()
    await page.getByRole('button', { name: 'W参数动作', exact: true }).click()
    await expect(modal.locator('input')).toHaveValue('')
    await modal.locator('input').fill('保留参数')
    await modal.getByRole('button', { name: '执行', exact: true }).click()
    await expect(modal.locator('.arco-alert')).toContainText('参数执行失败示例')
    await modal.getByRole('button', { name: '取消', exact: true }).click()
    await retain(page, width)
    await modal.getByRole('button', { name: '执行', exact: true }).click()
    await expect.poll(() => executions).toBe(2)
    try {
      await expect(modal.getByRole('button', { name: '取消', exact: true })).toBeDisabled()
      await modal.locator('.arco-modal-close-btn').click()
      await expect(modal).toBeVisible()
      await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
    } finally {
      release()
    }
    await expect(modal).toBeHidden()
    await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
    // Menu action uses the same parameter semantics, including successful close.
    await page.unroute('**/api/b/actions/w_dialog_fixture/170099/execute')
    await page.route('**/api/b/actions/w_dialog_fixture/170099/execute', (route) =>
      route.fulfill({ json: { code: 0, message: '菜单动作已执行' } }),
    )
    await mount(page, 'modules/portal/MenuActionDialog.vue', {
      entry: {
        table: 'fixture',
        label: action.label,
        action_table: 'w_dialog_fixture',
        action,
      },
    })
    const menuModal = page.locator('.f-menu-action-modal')
    await menuModal.getByRole('textbox', { name: '说明', exact: true }).fill('菜单参数')
    await capture(page, menuModal, 'menu-parameters', width)
    await page.keyboard.press('Escape')
    await expect(page.locator('.arco-modal-simple')).toContainText('放弃未保存的修改？')
    await page.keyboard.press('Escape')
    await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
    await expect(menuModal).toBeVisible()
    await menuModal.locator('.arco-modal-close-btn').click()
    await retain(page, width)
    await expect(menuModal.getByRole('textbox', { name: '说明', exact: true })).toHaveValue(
      '菜单参数',
    )
    await menuModal.getByRole('button', { name: '执行', exact: true }).click()
    await expect(menuModal).toContainText('菜单动作已执行')
    await menuModal.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(menuModal).toHaveCount(0)
    await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
  })
  test(`W 收尾：实例草稿与核对结论 ${width}`, async ({ page }) => {
    await login(page, width)
    await page.route('**/api/c/jobs/processes/972253/parameters', (route) =>
      route.fulfill({
        json: [
          {
            name: 'delay',
            description: '等待毫秒',
            type: 'N',
            required: true,
            default: '2000',
          },
        ],
      }),
    )
    await page.route('**/api/references/12237?*', (route) =>
      route.fulfill({ json: [{ id: 1, label: '演示队列' }] }),
    )
    let creates = 0
    await page.route('**/api/c/jobs/processes/972253/instances', (route) => {
      creates++
      expect(route.request().postDataJSON()).toMatchObject({
        queue_id: 1,
        record_no: 'W提交',
        params: { delay: '2000' },
      })
      return route.fulfill({ json: { instance_id: 42 } })
    })
    // 创建实例 is a managed field button (1040); its effect component opens the same dialog.
    const openInstance = () =>
      mount(page, 'modules/catalog/RegisteredActionEffect.vue', {
        effect: 'jobs.instance.create',
        table: 'sys_process',
        id: 972253,
      })
    await openInstance()
    const modal = page.locator('.c-instance-modal')
    await expect(modal.getByRole('textbox', { name: '等待毫秒', exact: true })).toHaveValue('2000')
    await modal.getByRole('textbox', { name: '实例记录标识', exact: true }).fill('W草稿')
    await capture(page, modal, 'create-instance', width)
    await modal.locator('.arco-modal-close-btn').click()
    await retain(page, width)
    expect(creates).toBe(0)
    await expect(modal.getByRole('textbox', { name: '实例记录标识', exact: true })).toHaveValue(
      'W草稿',
    )
    await modal.getByRole('button', { name: '取消', exact: true }).click()
    await discard(page)
    await openInstance()
    await expect(modal.getByRole('textbox', { name: '实例记录标识', exact: true })).toHaveValue('')
    await modal.getByRole('textbox', { name: '实例记录标识', exact: true }).fill('W提交')
    await modal.getByRole('button', { name: '创建实例', exact: true }).click()
    await expect(modal).toContainText('任务已生成 #42')
    expect(creates).toBe(1)
    await modal.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(modal).toBeHidden()
    await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
    let resolved = false
    await page.route('**/api/c/jobs/instances/42/runs', (route) =>
      route.fulfill({ json: [{ id: 42, status: 'unknown', message: '' }] }),
    )
    await page.route('**/api/c/jobs/runs/42', (route) =>
      route.fulfill({
        json: {
          id: 42,
          version: 1,
          status: resolved ? 'succeeded' : 'unknown',
          message: '请核对回执',
        },
      }),
    )
    await page.route('**/api/c/jobs/runs/42/logs', (route) => route.fulfill({ json: [] }))
    await page.route('**/api/c/jobs/runs/42/resolve', (route) => {
      resolved = true
      expect(route.request().postDataJSON().reason).toBe('已核对')
      return route.fulfill({ json: {} })
    })
    await page.route('**/api/data/sys_pinstance/42', (route) =>
      route.fulfill({ json: { id: 42, version: 1 } }),
    )
    // H7: 运行历史与日志 is the registered action jobs.instance.history (sys_action 189402);
    // its effect component opens the same run dialog.
    await mount(page, 'modules/catalog/RegisteredActionEffect.vue', {
      effect: 'jobs.instance.history',
      table: 'sys_pinstance',
      id: 42,
    })
    const run = page.locator('.c-run-modal')
    await run.getByRole('textbox', { name: '核对说明', exact: true }).fill('已核对')
    await run.getByRole('textbox', { name: '回执依据', exact: true }).fill('receipt-42')
    await capture(page, run, 'resolution', width)
    await run.getByRole('button', { name: '取消', exact: true }).click()
    await retain(page, width)
    await expect(run.getByRole('textbox', { name: '核对说明', exact: true })).toHaveValue('已核对')
    page.once('dialog', (dialog) => dialog.accept())
    await run.getByRole('button', { name: '保存核对结论', exact: true }).click()
    await expect(run.getByTestId('c-run-status')).toContainText('succeeded')
    await run.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(run).toBeHidden()
    await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
  })
  test(`W 收尾：嵌套新增草稿 ${width}`, async ({ page }) => {
    await login(page, width)
    const model = await call(page, '/meta/sys_dw_tools')
    const suffix = 'W嵌套新增-' + width + '-' + Date.now()
    await mount(page, 'components/object/NewRowForm.vue', { model, table: 'sys_dw_tools' }, true)
    await page.getByRole('button', { name: '新增行', exact: true }).click()
    const rowName = page
      .locator('.new-row-form')
      .getByRole('textbox', { name: '工具名称', exact: true })
    await rowName.fill(suffix)
    await page.getByRole('button', { name: '关闭容器', exact: true }).click()
    await retain(page, width)
    await expect(rowName).toHaveValue(suffix)
    await page.getByRole('button', { name: '关闭容器', exact: true }).click()
    await discard(page)
    await expect(rowName).toHaveCount(0)
    expect(
      (
        await call(
          page,
          '/data/sys_dw_tools?filter=' + encodeURIComponent(JSON.stringify({ name: suffix })),
        )
      ).total,
    ).toBe(0)
    await mount(
      page,
      'components/common/ReferenceCreate.vue',
      { table: 'sys_limitvalue_group' },
      true,
    )
    const modal = page.locator('.arco-modal:visible')
    await modal.getByRole('textbox', { name: '名称', exact: true }).fill(suffix)
    await capture(page, modal, 'reference-create', width)
    await page
      .getByRole('button', { name: '关闭容器', exact: true })
      .evaluate((button: HTMLElement) => button.click())
    await retain(page, width)
    await expect(modal.getByRole('textbox', { name: '名称', exact: true })).toHaveValue(suffix)
    await modal.getByRole('button', { name: '取消', exact: true }).click()
    await discard(page)
    await expect(modal).toHaveCount(0)
    expect(
      (
        await call(
          page,
          '/data/sys_limitvalue_group?filter=' +
            encodeURIComponent(JSON.stringify({ name: suffix })),
        )
      ).total,
    ).toBe(0)
  })
  test(`W 收尾：门户对象、外层列表及嵌套草稿关闭保护 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await login(page, width)
    const suffix = 'W关闭' + width + '-' + Date.now().toString(36)
    const cleanup: [string, number][] = []
    async function create(table: string, values: Record<string, unknown>) {
      const row = await call(page, '/data/' + table, values)
      cleanup.push([table, row.id])
      return row.id as number
    }
    try {
      const id = await create('sys_dw_tools', {
        name: suffix,
        sys_dw_link: 'https://example.invalid',
      })
      const meta = await call(page, '/meta/sys_dw_tools')
      const data = await create('sys_listdataconf', {
        name: suffix,
        sys_table_id: meta.id,
        mainurl: '/object?table=sys_dw_tools&id=@ID@',
        maintarget: '_self',
        columnmasks: '8',
        filter: JSON.stringify({ name: suffix }),
      })
      const ui = await create('sys_listuiconf', {
        name: suffix,
        liststyle: 'TABLE',
        morestyle: 'BAR',
        columncount: 1,
        pagesize: 10,
        showtitle: 'Y',
      })
      const object = await create('sys_objuiconf', {
        name: suffix,
        tableparamname: 'table',
        pkparamname: 'id',
        cols: 4,
        defaultaction: 'EDIT',
      })
      const binding = await create('sys_portal', {
        name: suffix,
        title: suffix,
        dataconf_id: data,
        listuiconf_id: ui,
        objuiconf_id: object,
      })
      await menu(page, 'sys_portal')
      // The first binding can already be selected while loadBindings finishes its content load.
      await expect(page.getByRole('button', { name: '刷新门户', exact: true })).not.toHaveClass(
        /arco-btn-loading/,
      )
      // The installed CRM portal ("我的待办") can be selected first and shows no title.
      const portalTitle = page.locator('.portal-title')
      if (!(await portalTitle.isVisible()) || (await portalTitle.textContent()) !== suffix) {
        await page.locator('.page-header-actions .arco-select-view').click()
        await page.locator('.arco-select-option:visible').filter({ hasText: suffix }).click()
      }
      await expect(page.locator('.portal-title')).toHaveText(suffix)
      await page.locator('.portal-table tbody button').first().click()
      const modal = page.locator('.a-portal-object')
      const field = modal.locator('[data-field-key="name"] input')
      await expect(field).toHaveValue(suffix)
      await field.fill(suffix + '修改')
      await capture(page, modal, 'portal-object', width)
      await modal.locator('.arco-modal-close-btn').click()
      await retain(page, width)
      await expect(field).toHaveValue(suffix + '修改')
      expect((await call(page, `/data/sys_dw_tools/${id}`)).name).toBe(suffix)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await discard(page)
      await page.locator('.portal-table tbody button').first().click()
      await expect(field).toHaveValue(suffix)
      await field.fill(suffix + '已保存')
      // Slow GET reloads must not keep a successfully saved portal object open.
      let releaseRead!: () => void
      let reading = false
      const readGate = new Promise<void>((resolve) => (releaseRead = resolve))
      const readCancelled = page.waitForEvent('requestfailed', {
        predicate: (request) =>
          new URL(request.url()).pathname === `/api/data/sys_dw_tools/${id}` &&
          request.method() === 'GET',
      })
      const recordRoute = (url: URL) => url.pathname === `/api/data/sys_dw_tools/${id}`
      await page.route(recordRoute, async (route) => {
        if (route.request().method() === 'GET') {
          reading = true
          await readGate
        }
        await route.continue()
      })
      try {
        await modal.getByRole('button', { name: '保存', exact: true }).click()
        await expect.poll(() => reading).toBe(true)
        await expect(modal.locator('.dirty-state')).toHaveCount(0)
        await modal
          .locator('.object-toolbar')
          .getByRole('button', { name: '关闭', exact: true })
          .click()
        await expect(modal).toHaveCount(0)
        await expect(page.locator('.portal-table tbody')).toContainText(suffix + '已保存')
      } finally {
        releaseRead()
      }
      expect((await readCancelled).failure()?.errorText).toBe('net::ERR_ABORTED')
      await page.unroute(recordRoute)
      await expect(modal).toHaveCount(0)
      expect((await call(page, `/data/sys_dw_tools/${id}`)).name).toBe(suffix + '已保存')
      await page.getByRole('button', { name: '查看来源列表', exact: true }).click()
      const source = page.locator('.a-portal-source')
      await source.getByRole('switch', { name: '编辑模式', exact: true }).click()
      await source
        .locator(`.ag-row[row-id="${id}"] .inline-cell-input`)
        .first()
        .fill('外层列表草稿')
      await source
        .locator(':scope > .arco-modal-footer')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await retain(page, width)
      await expect(
        source.locator(`.ag-row[row-id="${id}"] .inline-cell-input`).first(),
      ).toHaveValue('外层列表草稿')
      await capture(page, source, 'portal-list', width)
      await source.locator(':scope > .arco-modal-header .arco-modal-close-btn').click()
      await discard(page)
      await expect(source).toBeHidden()
      expect((await call(page, `/data/sys_dw_tools/${id}`)).name).toBe(suffix + '已保存')
      await page.getByRole('button', { name: '维护门户组件', exact: true }).click()
      const management = page.locator('.a-portal-management')
      await management.getByRole('button', { name: '打开记录 ' + binding, exact: true }).click()
      const nested = page.locator('.object-modal')
      await nested.locator('[data-field-key="title"] input').fill('嵌套对象草稿')
      // Simulate a container close request while its teleported editor is on top.
      await management
        .locator(':scope > .arco-modal-header .arco-modal-close-btn')
        .evaluate((button: HTMLElement) => button.click())
      await retain(page, width)
      await expect(nested.locator('[data-field-key="title"] input')).toHaveValue('嵌套对象草稿')
      await capture(page, nested, 'portal-nested', width)
      await management
        .locator(':scope > .arco-modal-header .arco-modal-close-btn')
        .evaluate((button: HTMLElement) => button.click())
      await discard(page)
      await expect(nested).toHaveCount(0)
      await expect(management).toBeHidden()
      expect((await call(page, `/data/sys_portal/${binding}`)).title).toBe(suffix)
      await page.getByRole('button', { name: '查看来源列表', exact: true }).click()
      await source.locator(`.ag-row[row-id="${id}"] .ag-selection-checkbox`).click()
      await source.getByRole('button', { name: '更多操作', exact: true }).first().hover()
      await page
        .locator('.arco-dropdown-option:visible')
        .filter({ hasText: /^复制$/ })
        .click()
      const copy = page.locator('.object-modal:visible').filter({
        has: page.getByRole('heading', { name: `新增下载工具 · 复制自 ${suffix}已保存` }),
      })
      const copyName = copy.getByRole('textbox', { name: '工具名称', exact: true })
      await copyName.fill(suffix + '复制草稿')
      await capture(page, copy, 'more-copy', width)
      await source
        .locator(':scope > .arco-modal-header .arco-modal-close-btn')
        .evaluate((button: HTMLElement) => button.click())
      await retain(page, width)
      await expect(copyName).toHaveValue(suffix + '复制草稿')
      await copy.locator('.arco-modal-close-btn').click()
      await discard(page)
      await expect(copy).toHaveCount(0)
      const rows = await call(
        page,
        '/data/sys_dw_tools?filter=' + encodeURIComponent(JSON.stringify({ name: suffix })),
      )
      expect(rows.total).toBe(1)
      expect(rows.rows[0].id).toBe(id)
      await source
        .locator(':scope > .arco-modal-footer')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(source).toBeHidden()
      await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
    } finally {
      for (const [table, id] of cleanup.reverse())
        await call(page, `/data/${table}/${id}`, undefined, 'DELETE')
    }
  })
}
