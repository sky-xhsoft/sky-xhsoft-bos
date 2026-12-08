import { mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { crmItem, crmRows } from './crm-fixture'
import { e2eSQL } from './meta-publish'
import { RequestRecorder } from './request-budget'
import { revealMenu } from './menu'
import { dismissNotifications } from './screenshot'

// Q3d foreground limits, including cancelled requests. Polling stays separately recorded.
const budgets = {
  bootstrap: 2,
  // login, options, menu, navigation, favorites, shell actions, home layout, inbox, exports,
  // inbox settings, plus the admin metadata-draft notice (capabilities + RELOAD_SCHEMA summary).
  'login-home': 12,
  // The CRM module opens its workspace (portal cards: ~25 data/config reads) before any list.
  'crm-workspace': 30,
  // 客户 is a tree list: every row is shown, so there is no page-size / next-page scene.
  'account-open': 14,
  'account-query': 1,
  'contact-open': 6,
  'contact-page-size': 2,
  'contact-next': 2,
  'contact-query': 2,
  'contact-object': 14,
  // 报价 tab: rows, actions, list capabilities + account/opportunity/assignee reference options.
  'contact-inline-tab': 6,
  // 活动 tab: rows, actions, list capabilities, assignee references, activity-type options.
  'contact-standalone-tab': 5,
  // 联系人偏好: meta, child lookup, the record and its option dictionary.
  'contact-one-to-one': 4,
  'contact-return-fields': 0,
  'contact-action': 1,
  'contact-save': 30,
  'contact-close': 2,
  'metadata-list': 7,
  'metadata-query': 1,
  // Record, print templates, counts, actions, legend choices, plus the form data-source
  // setting (its source and the FORM_VIRTUAL_SOURCE option dictionary).
  'metadata-object': 7,
  // Rows, actions, capabilities, two references and five option dictionaries; YESNO is no
  // longer pre-cached by an earlier scene since the CRM scenes replaced the teacher ones.
  'metadata-fields': 10,
  'metadata-relations': 5,
  'metadata-sql': 3,
} as const

async function listReady(page: Page) {
  await expect(
    page
      .locator('main .template-toolbar')
      .first()
      .getByRole('button', { name: '查找', exact: true }),
  ).not.toHaveClass(/loading/)
  await expect(page.locator('main .list-grid').first()).not.toHaveAttribute('inert', '')
  await expect(page.locator('main .ag-overlay-loading-center:visible')).toHaveCount(0)
}

async function openModule(page: Page, table: string) {
  await page
    .getByRole('button', { name: table === 'sys_table' ? '系统管理' : '客户关系', exact: true })
    .first()
    .click()
}

async function crmWorkspaceReady(page: Page) {
  await expect(page.locator('.crm-page')).toBeVisible()
  await expect(page.locator('.crm-page .crm-muted', { hasText: '加载中' })).toHaveCount(0)
}

async function openMenu(page: Page, table: string, enterModule = true) {
  if (enterModule) await openModule(page, table)
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
  await listReady(page)
}

async function query(page: Page, value: string, label = '名称') {
  await listReady(page)
  const finder = page.locator('main .query-card').first()
  const toggle = finder.locator('.query-toggle')
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
  await finder.getByRole('textbox', { name: label, exact: true }).fill(value)
  const response = page.waitForResponse((r) => {
    const url = new URL(r.url())
    return (
      url.pathname.startsWith('/api/data/') &&
      url.searchParams.get('filter')?.includes(value) === true
    )
  })
  await page
    .locator('main .template-toolbar')
    .first()
    .getByRole('button', { name: '查找', exact: true })
    .click()
  expect((await response).ok()).toBe(true)
  await listReady(page)
}

for (const width of [1440, 390]) {
  test(`Q3d 浏览器真实请求预算 ${width}`, async ({ page, request }, testInfo) => {
    test.setTimeout(240000)
    await page.setViewportSize({ width, height: 1000 })
    const directory = join(
      process.env.VERIFY_DIR!,
      'Q3d',
      (testInfo.project.name || 'chromium') +
        (testInfo.repeatEachIndex ? `-repeat-${testInfo.repeatEachIndex}` : ''),
    )
    await mkdir(directory, { recursive: true })
    const recorder = new RequestRecorder(page)
    const scenes: {
      name: keyof typeof budgets
      budget: number
      measurement: Awaited<ReturnType<RequestRecorder['measure']>>
    }[] = []
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    const measure = async (name: keyof typeof budgets, action: () => Promise<void>) => {
      let uiReadyMs = 0
      const measurement = {
        ...(await recorder.measure(async () => {
          const start = Date.now()
          await action()
          uiReadyMs = Date.now() - start
        })),
        uiReadyMs,
      }
      scenes.push({ name, budget: budgets[name], measurement })
      // Soft budget assertions keep the remaining evidence available on regression.
      expect
        .soft(measurement.foreground, `${name}: foreground API budget`)
        .toBeLessThanOrEqual(budgets[name])
      expect
        .soft(
          measurement.requests.every((r) => r.endMs !== undefined),
          `${name}: all requests completed`,
        )
        .toBe(true)
      const failures = measurement.failures.filter(
        (r) => !(name === 'bootstrap' && r.path === '/api/me' && r.status === 401),
      )
      // Saving reopens the master and disposes the retained one-to-one panel.
      // Its policy refresh may finish first or be cancelled; both still count in the budget.
      const disposedProfile = failures.filter(
        (r) =>
          name === 'contact-save' &&
          r.method === 'GET' &&
          r.path === '/api/meta/crm_contact_pref' &&
          r.failure === 'net::ERR_ABORTED' &&
          (r.status === undefined || r.status === 200),
      )
      expect
        .soft(disposedProfile.length, `${name}: disposed profile refresh`)
        .toBeLessThanOrEqual(1)
      expect
        .soft(
          failures.filter((r) => !disposedProfile.includes(r)),
          `${name}: HTTP failures/cancellations`,
        )
        .toEqual([])
      expect.soft(measurement.duplicateExtra, `${name}: duplicate API requests`).toBe(0)
      console.log(
        `Q3d ${width} ${name}: ${measurement.foreground}/${budgets[name]} (+${measurement.background} polling), duplicates=${measurement.duplicateExtra}`,
      )
    }
    const shot = async (name: string) => {
      await dismissNotifications(page)
      await expect(page.locator('.arco-message:visible')).toHaveCount(0)
      if (await page.locator('.record-modal:visible').count())
        await expect(page.locator('.record-modal:visible')).not.toHaveClass(
          /zoom-modal-enter-active/,
        )
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
        true,
      )
      await page.screenshot({
        path: join(directory, `${name}-${width}.png`),
        animations: 'disabled',
      })
    }
    const rows = crmRows()
    const relations = [
      'relation.contact.contact_pref',
      'relation.contact.task',
      'relation.contact.quote',
    ].map(crmItem)
    const modes = JSON.parse(
      e2eSQL(
        `select json_object_agg(id,displaymode) from sys_refbytable where id in (${relations.join(',')})`,
      ),
    ) as Record<string, string>
    let csrf = ''
    const fixtures: { table: string; id: number }[] = []
    let originalName: string | undefined
    const call = async (path: string, method = 'GET', data?: unknown) => {
      const response = await request.fetch('/api' + path, {
        method,
        data,
        headers: { 'X-XHSKY-CSRF': csrf, Origin: process.env.XHSKY_ORIGIN! },
      })
      expect(response.ok(), await response.text()).toBe(true)
      return response.json()
    }
    const object = page.locator('.record-modal:visible')
    const top = object.locator('.object-sections')
    try {
      csrf = (
        await call('/login', 'POST', {
          username: 'admin',
          password: process.env.XHSKY_ADMIN_PASSWORD!,
        })
      ).csrf
      const configure = `update sys_refbytable set displaymode=case when id=${relations[0]} then 'T' else 'I' end where id in (${relations.join(',')})`
      e2eSQL(configure)
      const account = await call(`/data/crm_account/${rows.account}`)
      // Fresh API-created rows make next-page a real user interaction even on a
      // pristine seed (only two accounts / two contacts). APIRequestContext traffic
      // is fixture setup, outside the browser recorder; all IDs are cleaned below.
      for (const table of ['crm_account', 'crm_contact']) {
        for (let index = 0; index < 11; index++) {
          const created = await call(`/data/${table}`, 'POST', {
            name: `Q3d ${width} ${index}`,
            ...(table === 'crm_contact'
              ? { account_id: rows.account }
              : { team_id: account.team_id }),
          })
          fixtures.push({ table, id: created.id })
        }
      }
      await measure('bootstrap', async () => {
        await page.goto('/')
        await expect(page.getByRole('textbox', { name: '用户名', exact: true })).toBeVisible()
      })
      await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
      await page
        .getByRole('textbox', { name: '密码', exact: true })
        .fill(process.env.XHSKY_ADMIN_PASSWORD!)
      await measure('login-home', async () => {
        await page.getByRole('button', { name: '登录', exact: true }).click()
        await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
      })
      await shot('home')
      await measure('crm-workspace', async () => {
        await openModule(page, 'crm_account')
        await crmWorkspaceReady(page)
      })
      await measure('account-open', () => openMenu(page, 'crm_account', false))
      await measure('account-query', () => query(page, '夹具客户甲', '客户名称'))
      await expect(
        page.getByRole('button', { name: `打开记录 ${rows.account}`, exact: true }),
      ).toBeVisible()
      await shot('account-list')
      await measure('contact-open', () => openMenu(page, 'crm_contact', false))
      await measure('contact-page-size', async () => {
        await page.getByRole('combobox', { name: '每页行数', exact: true }).selectOption('10')
        await listReady(page)
      })
      await measure('contact-next', async () => {
        await page.getByRole('button', { name: '下页', exact: true }).click()
        await expect(page.getByTestId('page-range')).toContainText('第 11')
        await listReady(page)
      })
      await measure('contact-query', () => query(page, '夹具联系人甲', '姓名'))
      await shot('contact-list')
      originalName = (await call(`/data/crm_contact/${rows.contact}`)).name
      await measure('contact-object', async () => {
        await page.getByRole('button', { name: `打开记录 ${rows.contact}`, exact: true }).click()
        await expect(object.locator('[data-field-key="name"] input')).toHaveValue('夹具联系人甲')
        await expect(top.getByRole('tab', { name: '联系人偏好 (1)', exact: true })).toBeVisible()
      })
      expect(
        scenes
          .at(-1)!
          .measurement.requests.filter(
            (r) =>
              /^\/api\/(?:data|meta)\/(?:crm_contact_pref|crm_activity|crm_quote)(?:[/?]|$)/.test(
                r.path,
              ) ||
              r.path.includes('/logs') ||
              r.path === '/api/forms/10010/table-sql',
          ),
      ).toEqual([])
      await expect(
        object.locator(
          '.child-card-standalone [role=tabpanel], .child-card-standalone .list-grid, .object-logs',
        ),
      ).toHaveCount(0)
      await shot('contact-object')
      await measure('contact-inline-tab', async () => {
        await object
          .locator('.child-card-inline')
          .getByRole('tab', { name: '报价单 (1)', exact: true })
          .click()
        await expect(object.locator('.child-card-inline').getByTestId('page-range')).toContainText(
          '共 1 条',
        )
      })
      await measure('contact-standalone-tab', async () => {
        await top.getByRole('tab', { name: '跟进记录 (0)', exact: true }).click()
        await expect(
          object.locator('.child-card-standalone').getByTestId('page-range'),
        ).toContainText('共 0 条')
      })
      await measure('contact-one-to-one', async () => {
        await top.getByRole('tab', { name: '联系人偏好 (1)', exact: true }).click()
        await expect(object.locator('.one-to-one-child:visible')).toHaveAttribute(
          'aria-busy',
          'false',
        )
        await expect(
          object.locator('.one-to-one-child [data-field-key="notes"] textarea'),
        ).toHaveValue('偏好邮件')
      })
      await shot('contact-profile')
      await measure('contact-return-fields', async () => {
        await top.getByRole('tab', { name: '对象信息', exact: true }).click()
        await expect(object.locator('.object-fields-area')).toBeVisible()
      })
      await measure('contact-action', async () => {
        await object.getByRole('button', { name: '已检查联系人', exact: true }).click()
        await expect(
          page.locator('.arco-message').filter({ hasText: '已检查联系人' }),
        ).toBeVisible()
      })
      await object
        .locator('.object-fields-area [data-field-key="name"] input')
        .fill('夹具联系人甲 Q3d')
      await measure('contact-save', async () => {
        const response = page.waitForResponse(
          (r) =>
            new URL(r.url()).pathname === `/api/data/crm_contact/${rows.contact}` &&
            r.request().method() === 'PATCH',
        )
        await object
          .locator('.object-toolbar')
          .getByRole('button', { name: '保存', exact: true })
          .click()
        expect((await response).ok()).toBe(true)
        await expect(
          object.locator('.object-fields-area [data-field-key="name"] input'),
        ).toHaveValue('夹具联系人甲 Q3d')
        await expect(object.getByText('有未保存的修改', { exact: true })).toHaveCount(0)
      })
      await measure('contact-close', async () => {
        await object
          .locator('.object-toolbar')
          .getByRole('button', { name: '关闭', exact: true })
          .click()
        await expect(object).toBeHidden()
        await listReady(page)
      })
      await measure('metadata-list', () => openMenu(page, 'sys_table'))
      await measure('metadata-query', () => query(page, 'SYS_TABLE'))
      await measure('metadata-object', async () => {
        await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
        // The field count follows the installed migrations; only require the loaded tab.
        await expect(top.getByRole('tab', { name: /^字段 \(\d+\)$/ })).toBeVisible()
      })
      // I5a: the FILTER control reuses the open object's own model, so the
      // record itself must not be fetched for it.
      expect(
        scenes
          .at(-1)!
          .measurement.requests.filter(
            (r) =>
              /^\/api\/(?:data|meta)\/(?:sys_column|sys_refbytable|sys_tablesql)(?:[/?]|$)/.test(
                r.path,
              ) ||
              r.path.includes('/logs') ||
              r.path === '/api/data/sys_table/10010',
          ),
      ).toEqual([])
      await shot('metadata-object')
      await measure('metadata-fields', async () => {
        // Counts follow the installed migrations: the list total must match the tab count.
        const tab = top.getByRole('tab', { name: /^字段 \(\d+\)$/ })
        const count = /\((\d+)\)/.exec((await tab.textContent()) ?? '')![1]
        await tab.click()
        await expect(
          object.locator('.child-card-standalone').getByTestId('page-range'),
        ).toContainText(`共 ${count} 条`)
      })
      await shot('metadata-fields')
      await measure('metadata-relations', async () => {
        const tab = top.getByRole('tab', { name: /^关联表 \(\d+\)$/ })
        const count = /\((\d+)\)/.exec((await tab.textContent()) ?? '')![1]
        await tab.click()
        await expect(
          object.locator('.child-card-standalone').getByTestId('page-range'),
        ).toContainText(`共 ${count} 条`)
        if (width === 1440)
          await expect(object.locator('.child-card-standalone .ag-header')).toContainText(
            '字段(关联到主表PK)',
          )
      })
      await shot('metadata-relations')
      await measure('metadata-sql', async () => {
        await top.getByRole('tab', { name: /表SQL/ }).click()
        const sql = object.locator('.table-sql-child:visible')
        await expect(sql).toHaveAttribute('aria-busy', 'false')
        await expect(sql).toContainText('已与定义一致')
      })
      expect(
        scenes.at(-1)!.measurement.requests.filter((r) => r.path === '/api/forms/10010/table-sql'),
      ).toHaveLength(1)
      await shot('metadata-sql')
      expect(scenes.map((s) => s.name)).toEqual(Object.keys(budgets))
      expect(errors).toEqual([])
    } finally {
      recorder.dispose()
      await writeFile(
        join(directory, `requests-${width}.json`),
        JSON.stringify(
          {
            width,
            fixtureTraffic: { transport: 'APIRequestContext (not browser)', created: fixtures },
            scenes,
            errors,
          },
          null,
          2,
        ),
      )
      await testInfo.attach(`Q3d requests ${width}`, {
        path: join(directory, `requests-${width}.json`),
        contentType: 'application/json',
      })
      if (csrf) {
        if (originalName !== undefined) {
          const row = await call(`/data/crm_contact/${rows.contact}`)
          await call(`/data/crm_contact/${rows.contact}`, 'PATCH', {
            name: originalName,
            _version: row._version,
          })
        }
        for (const fixture of [...fixtures].reverse())
          e2eSQL(`delete from ${fixture.table} where id=${Number(fixture.id)}`)
        const restore = relations
          .map((id) => `update sys_refbytable set displaymode='${modes[id]}' where id=${id}`)
          .join(';')
        e2eSQL(restore)
      }
    }
  })
}

for (const width of [1440, 390]) {
  test(`Q3d 只读富文本不加载编辑器 ${width}`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 1000 })
    const rows = crmRows()
    const resources: string[] = []
    page.on('request', (request) => resources.push(new URL(request.url()).pathname))
    await page.route(
      (url) =>
        url.pathname === `/api/data/crm_contact/${rows.contact}` &&
        url.searchParams.get('screen') === '1',
      async (route) => {
        const response = await route.fetch()
        const screen = await response.json()
        screen.model.display.object.defaultaction = 'VIEW'
        const field = screen.model.fields.find((field: { key: string }) => field.key === 'notes')
        expect(field).toBeTruthy()
        field.display_type = 'richtext'
        screen.record.notes =
          '<p>只读<strong>安全预览</strong></p><script>alert(1)</script><img src="x" onerror="alert(1)">'
        await route.fulfill({ response, json: screen })
      },
    )
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await openMenu(page, 'crm_contact')
    await page.getByRole('button', { name: `打开记录 ${rows.contact}`, exact: true }).click()
    const object = page.locator('.record-modal:visible')
    const preview = object.locator('[data-field-key="notes"] .richtext-preview')
    await expect(preview.locator('strong')).toHaveText('安全预览')
    await expect(preview.locator('script,[onerror],img[src="x"]')).toHaveCount(0)
    await expect(object.locator('[contenteditable="true"], .w-e-toolbar')).toHaveCount(0)
    await page.waitForLoadState('networkidle')
    expect(
      resources.filter((path) => /RichtextEditor|wangeditor|wangEditor|editor-for-vue/i.test(path)),
    ).toEqual([])
    const directory = join(process.env.VERIFY_DIR!, 'Q3d', 'readonly')
    await mkdir(directory, { recursive: true })
    await dismissNotifications(page)
    await preview.scrollIntoViewIfNeeded()
    await page.screenshot({
      path: join(directory, `readonly-${width}.png`),
      animations: 'disabled',
    })
    const path = join(directory, `resources-${width}.json`)
    await writeFile(
      path,
      JSON.stringify(
        {
          width,
          resources,
          fixture: 'browser-only readonly richtext screen; no metadata or record writes',
        },
        null,
        2,
      ),
    )
    await testInfo.attach(`Q3d readonly resources ${width}`, {
      path,
      contentType: 'application/json',
    })
  })
}
