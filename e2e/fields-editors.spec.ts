import { publishConfigurationChange, publishMetadata } from './meta-publish'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
async function call(page: Page, path: string, body?: unknown, method = body ? 'POST' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function configure(page: Page, id: number, type: 'richtext' | 'xml') {
  await menu(page, 'sys_column')
  await page.getByRole('button', { name: '更多条件 ▾', exact: true }).click()
  await page.getByRole('textbox', { name: '表内名称', exact: true }).fill('COMMENTS')
  await page.getByRole('textbox', { name: '所在表描述', exact: true }).fill('字段选项组')
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
  const modal = page.locator('.record-modal:visible')
  const display = modal.locator('[data-field-key="displaytype"] .arco-select-view')
  await display.scrollIntoViewIfNeeded()
  await display.click()
  await page
    .locator('.arco-select-option:visible')
    .filter({ hasText: type === 'richtext' ? /^富文本$/ : /xml/i })
    .click()
  await modal.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(async () => (await call(page, `/data/sys_column/${id}`)).displaytype).toBe(type)
  await publishMetadata(page)
  await modal.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(modal).toBeHidden()
}
async function shot(page: Page, name: string, width: number) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
  await page.mouse.move(0, 0)
  await page.screenshot({ path: `${verify}/CX3-${name}-${width}.png`, animations: 'disabled' })
}
for (const width of [1440, 390]) {
  test(`CX3 富文本与XML编辑保存查看列表 ${width}`, async ({ page }) => {
    test.setTimeout(180000)
    await page.setViewportSize({ width, height: 1000 })
    const dialogs: string[] = []
    page.on('dialog', async (dialog) => {
      dialogs.push(dialog.message())
      await dialog.dismiss()
    })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const metadata = await call(page, '/meta/sys_limitvalue_group')
    const field = metadata.fields.find((f: { key: string }) => f.key === 'comments')
    const old = await call(page, `/data/sys_column/${field.id}`)
    let id: number | undefined
    let releaseReload = () => {}
    // Add the existing COMMENTS column to the standard view in this browser only.
    // All field metadata and saved data still come from the live APIs.
    let viewing = false
    let historicalAttack = false
    const modelRoute = (url: URL) =>
      url.pathname === '/api/meta/sys_limitvalue_group' ||
      (url.pathname.startsWith('/api/data/sys_limitvalue_group') &&
        url.searchParams.get('screen') === '1')
    function customizeModel(model: typeof metadata) {
      if (viewing) model.display.object.defaultaction = 'VIEW'
      for (const layout of model.layouts) {
        if (!layout.selections.some((s: { key: string }) => s.key === 'comments'))
          layout.selections.push({
            key: 'comments',
            c: 'SYS_LIMITVALUE_GROUP.COMMENTS',
            d: field.label,
          })
      }
    }
    await page.route(modelRoute, async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      customizeModel(data.model ?? data)
      await route.fulfill({ response, json: data })
    })
    try {
      await call(
        page,
        `/data/sys_column/${field.id}`,
        { coltype: 'VARCHAR2(4000)', displayrows: 8 },
        'PATCH',
      )
      await configure(page, field.id, 'richtext')
      await menu(page, 'sys_limitvalue_group')
      const name = `CX3 编辑器 ${width}`
      await page.getByRole('button', { name: '＋ 新增', exact: true }).first().click()
      const modal = page.locator('.record-modal:visible')
      const content = modal.locator('[data-field-key="comments"]')
      const toolbar = modal.locator('.object-toolbar')
      await modal.locator('[data-field-key="name"] input').fill(name)
      const editor = content.locator('[contenteditable="true"]')
      await expect(editor).toBeVisible()
      await editor.fill('富文本正文：安全编辑与保存')
      // Paste rich HTML with an attack through the real editor's paste handler.
      await editor.evaluate((el) => {
        const data = new DataTransfer()
        data.setData(
          'text/html',
          '<p><strong>加粗</strong>与<a href="https://example.com">链接</a></p><img src=x onerror=alert(1)><script>alert(1)</script><iframe src="https://example.com"></iframe>',
        )
        el.dispatchEvent(
          new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: data }),
        )
      })
      await expect(editor.locator('strong')).toHaveText('加粗')
      expect(await content.locator('video,iframe,script,[onerror]').count()).toBe(0)
      // Upload through the toolbar and the existing POST /api/files endpoint.
      await editor.press('ControlOrMeta+End')
      await editor.press('Enter')
      await expect(content.locator('button[data-menu-key="uploadImage"]')).not.toHaveClass(
        /disabled/,
      )
      const chooser = page.waitForEvent('filechooser')
      await content.locator('button[data-menu-key="uploadImage"]').click()
      const png = Buffer.from(
        await page.evaluate(() => {
          const canvas = document.createElement('canvas')
          canvas.width = 480
          canvas.height = 120
          const ctx = canvas.getContext('2d')!
          ctx.fillStyle = '#e8f3ff'
          ctx.fillRect(0, 0, 480, 120)
          ctx.fillStyle = '#165dff'
          ctx.font = '28px sans-serif'
          ctx.fillText('CX3 图片上传', 24, 70)
          return canvas.toDataURL('image/png').split(',')[1]!
        }),
        'base64',
      )
      await (await chooser).setFiles({ name: 'CX3.png', mimeType: 'image/png', buffer: png })
      await expect(editor.locator('img[src^="/api/files/"]')).toBeVisible()
      const imageURL = await editor.locator('img[src^="/api/files/"]').getAttribute('src')
      await editor.locator('p').first().click()
      await content.scrollIntoViewIfNeeded()
      await shot(page, 'richtext-edit', width)
      // Keep the post-save record GET pending: Close must work during a read,
      // including while richtext images and unchanged child tables are loading.
      const reloadGate = new Promise<void>((resolve) => {
        releaseReload = resolve
      })
      let finishReload!: () => void
      const reloadFinished = new Promise<void>((resolve) => {
        finishReload = resolve
      })
      let signalReload!: () => void
      const reloadStarted = new Promise<void>((resolve) => {
        signalReload = resolve
      })
      let holdReload = true
      await page.route('**/api/data/sys_limitvalue_group/*', async (route) => {
        if (!holdReload || route.request().method() !== 'GET') return route.continue()
        holdReload = false
        const response = await route.fetch()
        signalReload()
        await reloadGate
        await route.fulfill({ response })
        finishReload()
      })
      const saved = page.waitForResponse(
        (r) =>
          r.url().endsWith('/api/data/sys_limitvalue_group') && r.request().method() === 'POST',
      )
      await toolbar.getByRole('button', { name: '保存', exact: true }).click()
      id = (await (await saved).json()).id
      await reloadStarted
      await expect(modal.locator('.object-title h1')).toHaveText('编辑字段选项组')
      const initialRow = await call(page, `/data/sys_limitvalue_group/${id}`)
      expect(initialRow.comments).toContain('<strong>加粗</strong>')
      expect(initialRow.comments).toContain(imageURL)
      const injection =
        '<p>服务器保留<strong>格式</strong></p><img src=x onerror=alert(1)><script>alert(1)</script><style>body{display:none}</style><iframe src="https://example.com"></iframe><a href="javascript:alert(1)">链接</a>'
      await call(
        page,
        `/data/sys_limitvalue_group/${id}`,
        { comments: injection + `<img src="${imageURL}">` },
        'PATCH',
      )
      const row = await call(page, `/data/sys_limitvalue_group/${id}`)
      expect(row.comments).toContain('<strong>格式</strong>')
      expect(row.comments).not.toMatch(/script|iframe|onerror|<style/)
      await toolbar.getByRole('button', { name: '关闭', exact: true }).click()
      await expect(modal).toBeHidden()
      releaseReload()
      await reloadFinished
      await shot(page, 'close-after-save', width)
      await page.unroute('**/api/data/sys_limitvalue_group/*')
      viewing = true
      await menu(page, 'sys_limitvalue_group')
      await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
      await page.getByRole('button', { name: '查找', exact: true }).click()
      // Richtext summary and tooltip contain only text, never HTML nodes.
      const cell = page.locator(`.ag-row[row-id="${id}"]:not(.ag-hidden) [col-id="comments"]`)
      await expect(cell).toContainText('服务器保留格式 链接')
      await expect(cell.locator('span[title]')).toHaveAttribute('title', '服务器保留格式 链接')
      await cell.scrollIntoViewIfNeeded()
      await shot(page, 'richtext-list', width)
      await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
      await expect(content.locator('.richtext-preview strong')).toHaveText('格式')
      await expect(content.locator('.richtext-preview img[src^="/api/files/"]')).toBeVisible()
      await shot(page, 'richtext-view', width)
      await toolbar.getByRole('button', { name: '关闭', exact: true }).click()
      await expect(modal).toBeHidden()
      // Simulate unsanitized historical HTML to exercise the second front-end boundary.
      const historicalRoute = (url: URL) => url.pathname === `/api/data/sys_limitvalue_group/${id}`
      await page.route(historicalRoute, async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        // route.fetch bypasses earlier handlers; the screen still needs the
        // same browser-only model fixture as the ordinary modelRoute response.
        if (data.model) customizeModel(data.model)
        if (historicalAttack) (data.record ?? data).comments = injection
        await route.fulfill({ response, json: data })
      })
      historicalAttack = true
      await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
      await expect(content.locator('.richtext-preview strong')).toHaveText('格式')
      expect(
        await content.locator('script,style,iframe,[onerror],[href^="javascript:"]').count(),
      ).toBe(0)
      await toolbar.getByRole('button', { name: '关闭', exact: true }).click()
      await expect(modal).toBeHidden()
      historicalAttack = false
      await page.unroute(historicalRoute)
      viewing = false
      await configure(page, field.id, 'xml')
      // Replace the previous richtext value before opening the XML editor.
      await call(page, `/data/sys_limitvalue_group/${id}`, { comments: '<root/>' }, 'PATCH')
      await menu(page, 'sys_limitvalue_group')
      await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
      const input = content.locator('textarea')
      await input.fill('<root>\n<item></root>')
      await toolbar.getByRole('button', { name: '保存', exact: true }).click()
      await expect(content.locator('[role="alert"]')).toContainText(/第\d+行第\d+列/)
      await content.scrollIntoViewIfNeeded()
      await shot(page, 'xml-edit-error', width)
      const invalid = await page.request.patch(`/api/data/sys_limitvalue_group/${id}`, {
        data: { comments: '<a/><b/>' },
        headers: { 'X-XHSKY-CSRF': (await (await page.request.get('/api/me')).json()).csrf },
      })
      expect(invalid.status()).toBe(422)
      const xml =
        '<root>' +
        Array.from({ length: 13 }, (_, i) => `<item n="${i}">甲</item>`).join('') +
        '</root>'
      await input.fill(xml)
      await content.getByRole('button', { name: '格式化', exact: true }).click()
      const formatted = await input.inputValue()
      expect(formatted).toContain('\n  <item n="0">甲</item>')
      await toolbar.getByRole('button', { name: '保存', exact: true }).click()
      await expect
        .poll(async () => (await call(page, `/data/sys_limitvalue_group/${id}`)).comments)
        .toBe(formatted)
      await shot(page, 'xml-edit', width)
      await toolbar.getByRole('button', { name: '关闭', exact: true }).click()
      await expect(modal).toBeHidden()
      viewing = true
      await menu(page, 'sys_limitvalue_group')
      await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await expect(cell).toContainText('<root> <item')
      await expect(cell.locator('span[title]')).toHaveAttribute('title', formatted)
      await cell.scrollIntoViewIfNeeded()
      await shot(page, 'xml-list', width)
      await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
      const pre = content.locator('pre')
      await expect(pre.locator('.xml-tag').first()).toHaveText('<root')
      await expect(pre.locator('.xml-attr').first()).toHaveText(' n')
      expect((await pre.innerText()).split('\n')).toHaveLength(12)
      await shot(page, 'xml-view', width)
      await content.getByRole('button', { name: '展开', exact: true }).click()
      await expect(pre).toHaveText(formatted)
      expect(dialogs).toEqual([])
      await toolbar.getByRole('button', { name: '关闭', exact: true }).click()
      await expect(modal).toBeHidden()
    } finally {
      releaseReload()
      if (id) await call(page, `/data/sys_limitvalue_group/${id}`, undefined, 'DELETE')
      await call(
        page,
        `/data/sys_column/${field.id}`,
        { displaytype: old.displaytype, coltype: old.coltype, displayrows: old.displayrows },
        'PATCH',
      )
    }
  })
}
