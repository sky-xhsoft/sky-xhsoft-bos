import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import type { Model } from '../web/src/api'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-t'
for (const width of [1440, 390]) {
  test(`T06/T07 排序反向、组合优先级、分页及草稿保护 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('button', { name: '系统管理', exact: true })).toBeVisible()
    const csrf = await page.evaluate(async () => (await (await fetch('/api/me')).json()).csrf)
    const post = async (table: string, values: Record<string, unknown>) => {
      const response = await page.request.post(`/api/data/${table}`, {
        headers: { 'X-XHSKY-CSRF': csrf },
        data: values,
      })
      expect(response.status()).toBe(201)
      return (await response.json()).id as number
    }
    const model = (await (await page.request.get('/api/meta/sys_limitvalue')).json()) as Model
    const defaultView = model.default_layout
    const baseView = model.layouts.find((layout) => layout.id === defaultView)!
    const group = await post('sys_limitvalue_group', { name: `T分页-${width}-${Date.now()}` })
    const ids: number[] = []
    try {
      const viewResponse = await page.request.post('/api/views/sys_limitvalue', {
        headers: { 'X-XHSKY-CSRF': csrf },
        data: {
          view: {
            ...baseView,
            id: 0,
            name: `T排序视图-${width}-${group}`,
            selections: baseView.selections.filter((selection) => selection.key !== 'comments'),
            orders: [
              { c: 'SYS_LIMITVALUE.COMMENTS', t: true },
              { c: 'SYS_LIMITVALUE.ORDERNO', t: true },
              { c: 'SYS_LIMITVALUE.VALUE', t: false },
            ],
          },
          default: true,
        },
      })
      expect(viewResponse.status()).toBe(200)
      for (let i = 0; i < 35; i++)
        ids.push(
          await post('sys_limitvalue', {
            sys_limitvalue_group_id: group,
            orderno: i % 3,
            value: `T${String(i).padStart(2, '0')}`,
            description: `T列表-${width}-${group}`,
          }),
        )
      await page.getByRole('button', { name: '系统管理', exact: true }).click()
      if (width === 390) await page.getByRole('button', { name: '展开菜单', exact: true }).click()
      await page
        .locator('aside')
        .getByRole('menuitem')
        .filter({ hasText: /^▤?字段选项值$/ })
        .click()
      await expect(page.getByRole('heading', { name: '字段选项值', exact: true })).toBeVisible()
      const queryInput = page
        .locator('.query-field')
        .filter({ hasText: /^显示$/ })
        .locator('input')
      await queryInput.fill(`T列表-${width}-${group}`)
      await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
        /loading/,
      )
      const initial = await responseFor(page, () =>
        page.getByRole('button', { name: '查找', exact: true }).click(),
      )
      expect(initial.url.searchParams.get('sort')).toBe('comments,orderno,value')
      expect(initial.url.searchParams.get('direction')).toBe('asc,asc,desc')
      await expect(page.locator('.ag-header-cell[col-id="comments"]')).toHaveCount(0)
      await expect(page.locator('.selection-note')).toContainText('35')
      const header = (key: string) =>
        page.locator(`.ag-header-cell[col-id="${key}"] .xhsky-sort-header`)
      await expect(header('orderno')).toHaveCSS('border-top-width', '0px')
      await expect(header('orderno').locator('small')).toHaveText('2')
      await expect(header('value').locator('small')).toHaveText('3')
      // Additive clicks preserve QLC orders absent from the visible grid.
      let data = await responseFor(page, () => header('value').click({ modifiers: ['Control'] }))
      expect(data.url.searchParams.get('sort')).toBe('comments,orderno,value')
      expect(data.url.searchParams.get('direction')).toBe('asc,asc,asc')
      data = await responseFor(page, () => header('value').click({ modifiers: ['Control'] }))
      expect(data.url.searchParams.get('sort')).toBe('comments,orderno,value')
      expect(data.url.searchParams.get('direction')).toBe('asc,asc,desc')
      // QLC's initial order is asc; repeated clicks must alternate indefinitely.
      data = await responseFor(page, () => header('orderno').click())
      expect(data.url.searchParams.get('sort')).toBe('orderno')
      expect(data.url.searchParams.get('direction')).toBe('desc')
      data = await responseFor(page, () => header('orderno').click())
      expect(data.url.searchParams.get('direction')).toBe('asc')
      data = await responseFor(page, () => header('value').click({ modifiers: ['Control'] }))
      expect(data.url.searchParams.get('sort')).toBe('orderno,value')
      expect(data.url.searchParams.get('direction')).toBe('asc,asc')
      data = await responseFor(page, () => header('value').click({ modifiers: ['Control'] }))
      expect(data.url.searchParams.get('direction')).toBe('asc,desc')
      const values = data.body.rows as { orderno: number; value: string }[]
      // First page (20 rows by default since 2026-11-10): the 12 rows with ORDERNO 0, then the
      // first 8 rows with ORDERNO 1, each group by VALUE descending.
      expect(values.map((row) => row.orderno)).toEqual([...Array(12).fill(0), ...Array(8).fill(1)])
      expect(values.map((row) => row.value)).toEqual([
        'T33',
        'T30',
        'T27',
        'T24',
        'T21',
        'T18',
        'T15',
        'T12',
        'T09',
        'T06',
        'T03',
        'T00',
        'T34',
        'T31',
        'T28',
        'T25',
        'T22',
        'T19',
        'T16',
        'T13',
      ])
      await capture(page, 'sort', width)
      // Ordinary click removes other sorts and reverses this existing column.
      data = await responseFor(page, () => header('value').click())
      expect(data.url.searchParams.get('sort')).toBe('value')
      expect(data.url.searchParams.get('direction')).toBe('asc')
      for (const modifier of ['Shift', 'Alt'] as const) {
        data = await responseFor(page, () => header('orderno').click({ modifiers: [modifier] }))
        expect(data.url.searchParams.get('sort')).toBe('value,orderno')
      }
      await expect(page.getByTestId('page-range')).toContainText('第 1–20 条，共 35 条')
      // Original paging is a row offset with 首页 / 上页 / 下页 / 末页 (pc.scrollPage).
      data = await responseFor(page, () =>
        page.locator('.list-pager').getByRole('button', { name: '下页', exact: true }).click(),
      )
      expect(data.body.start).toBe(20)
      await expect(page.getByTestId('page-range')).toContainText('第 21–35 条，共 35 条')
      await queryInput.fill(`T-pending-${width}`)
      data = await responseFor(page, () => header('orderno').click({ modifiers: ['Control'] }))
      expect(data.body.start).toBe(20)
      expect(data.body.total).toBe(35)
      expect(JSON.parse(data.url.searchParams.get('filter')!)).toEqual({
        description: { input: `T列表-${width}-${group}` },
      })
      expect(data.url.searchParams.get('sort')).toBe('value,orderno')
      expect(data.url.searchParams.get('direction')).toBe('asc,asc')
      data = await responseFor(page, () =>
        page.locator('.table-footer').getByRole('button', { name: '刷新', exact: true }).click(),
      )
      expect(data.body.start).toBe(20)
      expect(data.body.total).toBe(35)
      expect(JSON.parse(data.url.searchParams.get('filter')!)).toEqual({
        description: { input: `T列表-${width}-${group}` },
      })
      data = await responseFor(page, () =>
        page.locator('.list-pager').getByRole('button', { name: '上页', exact: true }).click(),
      )
      expect(data.body.start).toBe(0)
      // All original sizes (10 20 30 50 100 行/页); a new size keeps the start row.
      for (const size of [30, 50, 100, 20, 10]) {
        const select = page.getByRole('combobox', { name: '每页行数' })
        await expect(select.locator('option')).toHaveText(['10', '20', '30', '50', '100'])
        data = await responseFor(page, () => select.selectOption(String(size)))
        expect(data.body.start).toBe(0)
        expect(data.body.page_size).toBe(size)
        expect(data.body.rows).toHaveLength(Math.min(size, 35))
      }
      await expect(queryInput).toHaveValue(`T-pending-${width}`)
      await queryInput.fill(`T列表-${width}-${group}`)
      // 末页 shows the last N rows (start = total - range), not an aligned page.
      data = await responseFor(page, () =>
        page.getByRole('button', { name: '末页', exact: true }).click(),
      )
      expect(data.body.start).toBe(25)
      expect(data.body.rows).toHaveLength(10)
      await expect(page.getByTestId('page-range')).toContainText('第 26–35 条，共 35 条')
      await expect(page.getByRole('button', { name: '末页', exact: true })).toBeDisabled()
      await capture(page, 'pagination', width)
      data = await responseFor(page, () =>
        page.getByRole('button', { name: '首页', exact: true }).click(),
      )
      expect(data.body.start).toBe(0)
      await expect(page.getByRole('button', { name: '首页', exact: true })).toBeDisabled()
      // Page/size/order ask “尚未保存更改，你确认要放弃?”; refusing keeps the draft and reads nothing.
      await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
      const editor = page.locator('.ag-cell[col-id="value"] input').first()
      await editor.fill('T-draft')
      let reads = 0
      const count = (request: { url(): string }) => {
        if (request.url().includes('/api/data/sys_limitvalue?')) reads++
      }
      page.on('request', count)
      const refuse = async () => {
        const dialog = page
          .locator('.arco-modal:visible')
          .filter({ hasText: '尚未保存更改，你确认要放弃?' })
        await expect(dialog).toBeVisible()
        await dialog.getByRole('button', { name: '取消', exact: true }).click()
        await expect(dialog).toBeHidden()
      }
      await header('value').click()
      await refuse()
      await page.getByRole('button', { name: '下页', exact: true }).click()
      await refuse()
      await page.getByRole('combobox', { name: '每页行数' }).selectOption('30')
      await refuse()
      await expect(editor).toHaveValue('T-draft')
      await expect(page.locator('.ag-header-cell[col-id="value"]')).toHaveAttribute(
        'aria-sort',
        'ascending',
      )
      expect(reads).toBe(0)
      page.off('request', count)
      await responseFor(page, () =>
        page.getByRole('button', { name: '取消修改', exact: true }).click(),
      )
      await expect(page.locator('.ag-cell[col-id="value"] input').first()).not.toHaveValue(
        'T-draft',
      )
      await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
      await page
        .locator('.query-field')
        .filter({ hasText: /^显示$/ })
        .locator('input')
        .fill('T-empty-result')
      data = await responseFor(page, () =>
        page.getByRole('button', { name: '查找', exact: true }).click(),
      )
      expect(data.body.total).toBe(0)
      await expect(page.getByTestId('page-range')).toContainText('第 0–0 条，共 0 条')
      await expect(page.getByRole('button', { name: '首页', exact: true })).toBeDisabled()
      await expect(page.getByRole('button', { name: '末页', exact: true })).toBeDisabled()
    } finally {
      expect(
        (
          await page.request.post('/api/views/sys_limitvalue', {
            headers: { 'X-XHSKY-CSRF': csrf },
            data: { default_id: defaultView },
          })
        ).status(),
      ).toBe(200)
      for (const id of ids)
        expect(
          (
            await page.request.delete(`/api/data/sys_limitvalue/${id}`, {
              headers: { 'X-XHSKY-CSRF': csrf },
            })
          ).status(),
        ).toBe(200)
      expect(
        (
          await page.request.delete(`/api/data/sys_limitvalue_group/${group}`, {
            headers: { 'X-XHSKY-CSRF': csrf },
          })
        ).status(),
      ).toBe(200)
    }
  })
}
async function responseFor(page: Page, action: () => Promise<unknown>) {
  const response = page.waitForResponse((r) => {
    const url = new URL(r.url())
    return (
      url.pathname === '/api/data/sys_limitvalue' &&
      url.searchParams.has('start') &&
      r.request().method() === 'GET'
    )
  })
  const [result] = await Promise.all([response, action()])
  expect(result.status()).toBe(200)
  return { url: new URL(result.url()), body: await result.json() }
}

async function capture(page: Page, name: string, width: number) {
  if (width === 390) {
    // Group and order columns are each 165px in this fixed fixture. Align the
    // value column after the pinned controls so its sort and values remain visible.
    await page.locator('.ag-body-horizontal-scroll-viewport').evaluate((element) => {
      element.scrollLeft = 330
    })
    await page.evaluate(
      () =>
        new Promise<void>((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
        ),
    )
  }
  await page.screenshot({ path: `${verify}/T-${name}-${width}.png`, animations: 'disabled' })
}
