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
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}

async function call(page: Page, path: string, body?: unknown, method = body ? 'POST' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: {
      'X-XHSKY-CSRF': me.csrf,
      Origin: new URL(page.url()).origin,
      'Idempotency-Key': crypto.randomUUID(),
    },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}

async function size(modal: Locator, width: number, height = 900, audit = false) {
  await expect(modal).toBeVisible()
  await expect(modal).not.toHaveClass(/zoom-modal-enter-active/)
  const box = (await modal.boundingBox())!
  const desktopWidth = audit
    ? Math.min(1280, width - 24)
    : Math.max(Math.min(956, width - 24), width - 200)
  expect(Math.abs(box.width - (width <= 700 ? width : desktopWidth))).toBeLessThanOrEqual(1)
  expect(
    Math.abs(
      box.height - (width <= 700 ? height : Math.max(Math.min(570, height - 24), height - 150)),
    ),
  ).toBeLessThanOrEqual(1)
  if (width <= 700) {
    expect(box.x).toBe(0)
    expect(box.y).toBe(0)
  } else {
    // showObject2 → artDialog defaults: centred, top 38.2% of the free height.
    expect(Math.abs(box.x - (width - box.width) / 2)).toBeLessThanOrEqual(1)
    expect(Math.abs(box.y - 0.382 * Math.max(0, height - box.height))).toBeLessThanOrEqual(2)
  }
  return box
}

async function capture(page: Page, modal: Locator, name: string, width: number) {
  await size(modal, width, 900, name === 'audit')
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${verify}/X-object-size-${name}-${width}.png`,
    animations: 'disabled',
  })
}

async function fixedChrome(modal: Locator) {
  await expect(modal).toBeVisible()
  await expect(modal).not.toHaveClass(/zoom-modal-enter-active/)
  const chrome = modal.locator(
    ':scope > .arco-modal-header, :scope > .arco-modal-footer, :scope > .arco-modal-body > .object-toolbar, :scope > .arco-modal-body > .object-sections, :scope > .arco-modal-body > .d-audit-toolbar',
  )
  const before = await chrome.evaluateAll((els) =>
    els.map((el) => el.getBoundingClientRect().toJSON()),
  )
  const content = modal.locator(':scope > .arco-modal-body > .record-content')
  await expect(content).toBeVisible()
  await content.evaluate((el) => {
    el.scrollTop = el.scrollHeight
  })
  const after = await chrome.evaluateAll((els) =>
    els.map((el) => el.getBoundingClientRect().toJSON()),
  )
  expect(after).toEqual(before)
  const modalBox = (await modal.boundingBox())!
  for (const rect of after) {
    expect(rect.top).toBeGreaterThanOrEqual(modalBox.y)
    expect(rect.bottom).toBeLessThanOrEqual(modalBox.y + modalBox.height)
  }
  await expect(modal.locator(':scope > .arco-modal-body')).toHaveCSS('overflow', 'hidden')
  await expect(content).toHaveCSS('overflow', 'auto')
  await content.evaluate((el) => {
    el.scrollTop = 0
  })
}

// Mount real components with the running app's Arco registration. All metadata,
// record reads and writes still use the actual isolated E2E API/database.
async function mount(page: Page, component: string, props: Record<string, unknown> = {}) {
  await page.evaluate(
    async ({ component, props }) => {
      // The Vue module the running app loaded (its URL depends on Vite's cache directory);
      // importing another copy would mount with a second Vue instance.
      const vuePath =
        performance
          .getEntriesByType('resource')
          .map((entry) => entry.name)
          .find((name) => /\/deps\/vue\.js(\?|$)/.test(name)) ?? '/node_modules/.vite/deps/vue.js'
      const { createApp, h } = await import(vuePath)
      const { default: Component } = await import('/src/' + component)
      const root = document.querySelector<HTMLElement>('#app')!
      root.style.display = 'none'
      const previous = document.getElementById('x-size-fixture') as
        (HTMLElement & { __vue_app__?: { unmount: () => void } }) | null
      previous?.__vue_app__?.unmount()
      previous?.remove()
      const host = document.createElement('div')
      host.id = 'x-size-fixture'
      document.body.append(host)
      const app = createApp({
        render: () => h(Component, { ...props, onClose: () => app.unmount() }),
      })
      const existing = (
        root as HTMLElement & {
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
    { component, props },
  )
}

for (const width of [1440, 390]) {
  test(`X 对象固定尺寸：三表全部页签、上一条下一条与加载 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await login(page, width)
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    let baseline: { width: number; height: number } | undefined
    for (const table of ['sys_table', 'sys_subsystem', 'sys_param']) {
      await revealMenu(page, table)
      await page.locator(`aside [data-table="${table}"]`).last().click()
      const openers = page
        .locator('.workspace .list-grid')
        .getByRole('button', { name: /^打开记录 / })
      await expect(openers.nth(1)).toBeVisible()
      const firstID = (await openers.nth(0).getAttribute('aria-label'))!.replace('打开记录 ', '')
      const secondID = (await openers.nth(1).getAttribute('aria-label'))!.replace('打开记录 ', '')
      const modal = page.locator('.object-modal')
      let hold = false
      let requested!: () => void
      let release!: () => void
      const recordURL = (url: URL) => new RegExp(`^/api/data/${table}/[0-9]+$`).test(url.pathname)
      await page.route(recordURL, async (route) => {
        if (hold) {
          const gate = new Promise<void>((resolve) => {
            release = resolve
          })
          requested()
          await gate
        }
        await route.continue()
      })
      async function checkSize() {
        const box = await size(modal, width)
        baseline ??= box
        expect(Math.abs(box.width - baseline.width)).toBeLessThanOrEqual(1)
        expect(Math.abs(box.height - baseline.height)).toBeLessThanOrEqual(1)
      }
      async function loadingAction(action: () => Promise<unknown>, shot?: string) {
        const arrived = new Promise<void>((resolve) => {
          requested = resolve
        })
        hold = true
        await action()
        await arrived
        try {
          await expect(modal.locator('.record-content')).toHaveClass(/arco-spin-loading/)
          await checkSize()
          if (shot) await capture(page, modal, `${table}-${shot}`, width)
        } finally {
          hold = false
          release()
        }
        await expect(modal.locator('.record-content')).not.toHaveClass(/arco-spin-loading/)
        await checkSize()
      }
      await loadingAction(() => openers.first().click(), 'loading')
      // Observe every layout change between stable opening and closing, including
      // the entire navigation request, rather than just checking its endpoints.
      await modal.evaluate((el) => {
        const target = el as HTMLElement & {
          sizes: number[][]
          sizeObserver: ResizeObserver
        }
        target.sizes = []
        target.sizeObserver = new ResizeObserver(() => {
          const rect = target.getBoundingClientRect()
          target.sizes.push([rect.width, rect.height])
        })
        target.sizeObserver.observe(target)
      })
      async function allTabs(screenshots: boolean) {
        const tabs = modal.getByRole('tablist', { name: '对象页签' }).getByRole('tab')
        expect(await tabs.count()).toBeGreaterThanOrEqual(2)
        for (let index = 0; index < (await tabs.count()); index++) {
          await tabs.nth(index).click()
          await expect(tabs.nth(index)).toHaveAttribute('aria-selected', 'true')
          await checkSize()
          await fixedChrome(modal)
          if (screenshots) await capture(page, modal, `${table}-tab-${index}`, width)
        }
      }
      await expect(modal.locator('.object-title .arco-tag')).toHaveText('# ' + firstID)
      await allTabs(true)
      await loadingAction(() =>
        modal.getByRole('button', { name: '下一条 →', exact: true }).click(),
      )
      await expect(modal.locator('.object-title .arco-tag')).toHaveText('# ' + secondID)
      await allTabs(false)
      await loadingAction(() =>
        modal.getByRole('button', { name: '← 上一条', exact: true }).click(),
      )
      await expect(modal.locator('.object-title .arco-tag')).toHaveText('# ' + firstID)
      await allTabs(false)
      const samples = await modal.evaluate((el) => {
        const target = el as HTMLElement & {
          sizes: number[][]
          sizeObserver: ResizeObserver
        }
        target.sizeObserver.disconnect()
        return target.sizes
      })
      expect(samples.length).toBeGreaterThan(0)
      for (const [sampleWidth, sampleHeight] of samples) {
        expect(Math.abs(sampleWidth - baseline!.width)).toBeLessThanOrEqual(1)
        expect(Math.abs(sampleHeight - baseline!.height)).toBeLessThanOrEqual(1)
      }
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(modal).toHaveCount(0)
      await page.unroute(recordURL)
    }
  })

  test(`X 同类大对象与门户嵌套统一尺寸 ${width}`, async ({ page }) => {
    test.setTimeout(90000)
    await login(page, width)
    const name = 'X尺寸-' + width + '-' + Date.now()
    const doc = await call(page, '/data/q4_test_document', { name, amount_cents: 100 })
    await call(page, '/d/actions', {
      action: 'submit',
      table: 'q4_test_document',
      id: doc.id,
      version: 1,
    })
    await mount(page, 'modules/listops/PortalObject.vue', {
      table: 'q4_test_document',
      id: doc.id,
      config: {},
    })
    const portal = page.locator('.a-portal-object')
    await expect(portal.locator('.object-form')).toBeVisible()
    await fixedChrome(portal)
    await capture(page, portal, 'portal', width)
    await portal
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await expect(portal).toHaveCount(0)

    await mount(page, 'components/common/ReferenceCreate.vue', {
      table: 'sys_limitvalue_group',
    })
    const create = page.locator('.reference-create-modal')
    await expect(create.locator('.object-form')).toBeVisible()
    await fixedChrome(create)
    await capture(page, create, 'reference-create', width)
    await create.getByRole('button', { name: '取消', exact: true }).click()
    await expect(create).toHaveCount(0)

    await mount(page, 'views/DataPage.vue', { table: 'q4_test_document', label: '测试审批单据' })
    await page.locator('#x-size-fixture .query-fields input').first().fill(name)
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page.getByRole('button', { name: '打开记录 ' + doc.id, exact: true }).click()
    const document = page.locator('.record-modal')
    await expect(document.locator('.object-form')).toBeVisible()
    await fixedChrome(document)
    await capture(page, document, 'document', width)
    await document.getByRole('button', { name: '审批记录', exact: true }).click()
    const audit = page.locator('.d-audit-modal')
    await expect(audit.locator('.record-content')).toBeVisible()
    await fixedChrome(audit)
    await capture(page, audit, 'audit', width)
    await audit.getByRole('button', { name: '查看工作流', exact: true }).click()
    await expect(audit.getByTestId('workflow-history')).toBeVisible()
    // The two-column approval design has its own desktop width.
    await size(audit, width, 900, true)
    await audit.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(audit).toHaveCount(0)
    await document.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(document).toHaveCount(0)

    const cleanup: [string, number][] = []
    async function createRow(table: string, values: Record<string, unknown>) {
      const row = await call(page, '/data/' + table, values)
      cleanup.push([table, row.id])
      return row.id as number
    }
    try {
      const data = await createRow('sys_listdataconf', {
        name,
        sys_table_id: 973000,
        mainurl: '/object?table=q4_test_document&id=@ID@',
        maintarget: '_self',
        columnmasks: '8',
        filter: JSON.stringify({ name: doc.name }),
      })
      const ui = await createRow('sys_listuiconf', {
        name,
        liststyle: 'TABLE',
        morestyle: 'BAR',
        columncount: 1,
        pagesize: 10,
        showtitle: 'Y',
      })
      const binding = await createRow('sys_portal', {
        name,
        title: name,
        dataconf_id: data,
        listuiconf_id: ui,
      })
      await mount(page, 'modules/listops/PortalPage.vue')
      await page.getByRole('button', { name: '维护门户组件', exact: true }).click()
      const management = page.locator('.a-portal-management')
      await management.getByRole('button', { name: '打开记录 ' + binding, exact: true }).click()
      const nested = page.locator('.object-modal')
      await expect(nested.locator('.object-form')).toBeVisible()
      await fixedChrome(nested)
      await capture(page, nested, 'portal-nested', width)
      // showObject2 size (window - 200 x window - 150) and the 956 x 570 floor.
      if (width === 1440) {
        await page.setViewportSize({ width: 1000, height: 1000 })
        await size(nested, 1000, 1000)
        await page.setViewportSize({ width: 1440, height: 900 })
        await size(nested, width)
      }
      await nested
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(nested).toHaveCount(0)
      await management
        .locator(':scope > .arco-modal-footer')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(management).toBeHidden()
    } finally {
      for (const [table, id] of cleanup.reverse())
        await call(page, `/data/${table}/${id}`, undefined, 'DELETE')
    }
  })
}
