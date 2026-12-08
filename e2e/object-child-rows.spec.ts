import {
  publishConfigurationChange,
  publishSQLConfiguration,
  restoreMetadata,
} from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { randomUUID } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { revealMenu } from './menu'

const verify = process.env.VERIFY_DIR!

/** Open the query area once the list is ready (isVisible() does not wait and could close it). */
async function openQuery(query: Locator) {
  const toggle = query.locator('.query-toggle')
  await expect(toggle).toBeVisible()
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
}

async function login(page: Page, width: number) {
  await page.setViewportSize({ width, height: 900 })
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
}

async function call(
  page: Page,
  path: string,
  body?: unknown,
  method = body ? 'POST' : 'GET',
  publish = true,
) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok() && publish) await publishConfigurationChange(page, path, method)
  return response.json()
}

async function menu(page: Page, table: string) {
  const entries = (await call(page, '/menu')) as { table: string; label: string }[]
  const key = entries.find((entry) => entry.table === table || entry.label === table)!.table
  await revealMenu(page, key)
  await page.locator(`aside [data-table="${key}"]`).last().click()
}

// Each test owns its parent definitions and every child row. No published table's
// seeded field count or list ordering participates in the expected results.
function sql(query: string) {
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
  // Same isolation rule as scripts/e2e.sh: only the disposable E2E database may be written.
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

function ownedRecords(page: Page) {
  const cleanup: [string, number][] = []
  return {
    async create(table: string, values: Record<string, unknown>, publish = true, query = '') {
      const row = await call(page, '/data/' + table + query, values, 'POST', publish)
      cleanup.push([table, row.id])
      return row.id as number
    },
    async dispose() {
      // Publish the restored fixture set once; per-row publication can exhaust the test
      // timeout after all UI assertions have passed, leaving the remaining rows behind.
      await restoreMetadata(page, async () => {
        const failures: string[] = []
        for (const [table, id] of cleanup.reverse()) {
          try {
            await call(page, `/data/${table}/${id}`, undefined, 'DELETE', false)
          } catch (error) {
            failures.push(`${table}/${id}: ${String(error)}`)
          }
        }
        expect(
          failures,
          'all owned records must be removed, including after a failed assertion',
        ).toEqual([])
      })
    },
  }
}

type ChildRecord = { id: number; name: string; count: number }

async function childRecords(
  page: Page,
  owned: ReturnType<typeof ownedRecords>,
  prefix: string,
  counts: number[],
) {
  const subsystem = await owned.create('sys_subsystem', { name: prefix })
  const category = await owned.create('sys_tablecategory', {
    name: prefix,
    sys_subsystem_id: subsystem,
  })
  const parents: ChildRecord[] = []
  for (const count of counts) {
    const name = `${prefix}_${parents.length}`
    const id = await owned.create(
      'sys_table',
      { name, description: name, sys_tablecategory_id: category },
      false,
    )
    await call(page, `/forms/${id}/table-sql/sharing`, { cross_tenant_shared: true }, 'POST', false)
    parents.push({ id, name, count })
    for (let index = 1; index <= count; index++) {
      await owned.create(
        'sys_column',
        {
          dbname: `Y_FIELD_${index}`,
          description: `${name}字段${index}`,
          coltype: 'VARCHAR2(80)',
          mask: '1111111111',
          show_comments: 'N',
          orderno: index,
        },
        false,
        `?parent_table=sys_table&parent_id=${id}`,
      )
    }
    // These inactive definitions have no business storage. Keep the exact number
    // of editor rows by removing the generated fields before the first publication.
    sql(
      'select id from b_policy_state where id=1 for update; ' +
        `update sys_table set isactive='N',pk_column_id=null,ak_column_id=null,dk_column_id=null where id=${id}; ` +
        `delete from sys_column where sys_table_id=${id} and xhsky_source->>'z_callback'='AD_TABLE_AC'`,
    )
  }
  return parents
}

async function openRecord(list: Locator, record: ChildRecord) {
  const query = list.locator('.query-card')
  const name = query.getByRole('textbox', { name: '名称', exact: true })
  await openQuery(query)
  await name.fill(record.name)
  await name.press('Enter')
  await list.getByRole('button', { name: `打开记录 ${record.id}`, exact: true }).click()
}

async function selectChild(page: Page, record: ChildRecord) {
  const modal = page.locator('.object-modal')
  await expect(modal).toBeVisible()
  await expect(modal).not.toHaveClass(/zoom-modal-enter-active/)
  await expect(modal.locator('.object-title .arco-tag')).toHaveText('# ' + record.id)
  const tab = modal.getByRole('tab', { name: `字段 (${record.count})`, exact: true })
  await tab.click()
  await expect(modal.locator('.child-card').getByTestId('page-range')).toContainText(
    `第 ${record.count ? 1 : 0}–${Math.min(10, record.count)} 条，共 ${record.count} 条`,
  )
  return modal
}

async function openChild(page: Page, record: ChildRecord) {
  await menu(page, 'sys_table')
  await openRecord(page.locator('.workspace .data-page-base'), record)
  return selectChild(page, record)
}

async function close(modal: Locator) {
  await modal.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(modal).toHaveCount(0)
}

async function gridHeight(child: Locator) {
  return (await child.locator('.list-grid').boundingBox())!.height
}

async function checkRows(child: Locator, count: number) {
  const grid = child.locator('.list-grid')
  await expect(child.locator('.list-grid-container')).toHaveJSProperty('inert', false)
  await expect(grid.locator('.ag-row')).toHaveCount(count)
  // AG Grid 36's body viewport includes the header and all pinned columns.
  const viewport = grid.locator('.ag-grid-viewport')
  await expect
    .poll(() => viewport.evaluate((el) => el.scrollHeight - el.clientHeight))
    .toBeLessThanOrEqual(0)
  await expect(grid.locator('.ag-body-vertical-scroll')).toBeHidden()
  const box = (await viewport.boundingBox())!
  const scrollbar = grid.locator('.ag-body-horizontal-scroll')
  const track = (await scrollbar.isVisible()) ? await scrollbar.boundingBox() : null
  const bottom = track ? Math.min(box.y + box.height, track.y) : box.y + box.height
  for (const row of await grid.locator('.ag-row').all()) {
    const rect = (await row.boundingBox())!
    expect(rect.y).toBeGreaterThanOrEqual(box.y)
    expect(rect.y + rect.height).toBeLessThanOrEqual(bottom)
  }
  return gridHeight(child)
}

async function capture(page: Page, modal: Locator, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBe(0)
  const box = (await modal.boundingBox())!
  // showObject2: window - 200 x window - 150 (viewport 900 high).
  expect(Math.abs(box.width - (width === 390 ? 390 : width - 200))).toBeLessThanOrEqual(1)
  expect(Math.abs(box.height - (width === 390 ? 900 : 750))).toBeLessThanOrEqual(1)
  // Grid columns may scroll horizontally; the dialog content must not overflow.
  const content = modal.locator(':scope > .arco-modal-body > .record-content')
  expect(await content.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  await page.screenshot({
    path: `${verify}/Y-child-rows-${name}-${width}.png`,
    animations: 'disabled',
  })
}

async function pageSize(child: Locator, value: number) {
  await child.getByRole('combobox', { name: '每页行数' }).selectOption(String(value))
  await expect(child.getByRole('combobox', { name: '每页行数' })).toHaveValue(String(value))
}

for (const width of [1440, 390]) {
  test(`Y 子表完整行、稳定高度、空态和每页条数 ${width}`, async ({ page }) => {
    test.setTimeout(90000)
    await login(page, width)
    const owned = ownedRecords(page)
    const prefix = 'y_rows_' + randomUUID().replaceAll('-', '').slice(0, 16)
    try {
      const [full, short, emptyRecord] = await childRecords(page, owned, prefix, [25, 4, 0])
      let modal = await openChild(page, full)
      let child = modal.locator('.child-card')
      await expect(child.locator('.toolbar-query-actions .child-quick-search')).toBeVisible()
      await expect(child.locator('.table-footer .child-quick-search')).toHaveCount(0)
      const tenHeight = await checkRows(child, 10)
      const viewport = child.locator('.ag-grid-viewport')
      await viewport.evaluate((el) => {
        el.scrollLeft = el.scrollWidth
      })
      await expect.poll(() => viewport.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0)
      await checkRows(child, 10)
      await viewport.evaluate((el) => {
        el.scrollLeft = 0
      })
      await capture(page, modal, 'ten', width)
      if (width === 1440) {
        // Child tables have the quick search (条件 … 满足 … 查找) instead of a query form.
        for (const selector of [
          '.child-quick-search',
          '.template-toolbar',
          '.table-footer',
          '.new-row-card',
        ])
          await expect(child.locator(selector)).toBeInViewport({ ratio: 1 })
      }

      // 末页 shows the last 10 rows (start = total - range, original scrollPage).
      await child.getByRole('button', { name: '末页', exact: true }).click()
      await checkRows(child, Math.min(10, full.count))
      expect(Math.abs((await gridHeight(child)) - tenHeight)).toBeLessThanOrEqual(1)
      await capture(page, modal, 'last-page', width)
      // A new 行/页 keeps the start row, so go back to the first row before resizing.
      await child.getByRole('button', { name: '首页', exact: true }).click()
      await checkRows(child, 10)

      await pageSize(child, 20)
      const twentyHeight = await checkRows(child, 20)
      const rowHeight = await page.evaluate(() =>
        parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--density-row')),
      )
      expect(Math.abs(twentyHeight - tenHeight - 10 * rowHeight)).toBeLessThanOrEqual(1)
      await capture(page, modal, 'twenty', width)
      // Pagination/new row stay reachable by scrolling only the record content.
      await child.getByRole('button', { name: '新增行', exact: true }).scrollIntoViewIfNeeded()
      await expect(child.getByRole('button', { name: '新增行', exact: true })).toBeInViewport({
        ratio: 1,
      })
      await capture(page, modal, 'twenty-footer', width)

      await pageSize(child, 50)
      await checkRows(child, full.count)
      expect(Math.abs((await gridHeight(child)) - tenHeight - 40 * rowHeight)).toBeLessThanOrEqual(
        1,
      )
      await pageSize(child, 10)
      await checkRows(child, 10)
      expect(Math.abs((await gridHeight(child)) - tenHeight)).toBeLessThanOrEqual(1)

      await close(modal)
      modal = await openChild(page, emptyRecord)
      child = modal.locator('.child-card')
      await checkRows(child, 0)
      await expect(child.locator('.grid-empty')).toContainText('暂无数据')
      expect(Math.abs((await gridHeight(child)) - tenHeight)).toBeLessThanOrEqual(1)
      const empty = (await child.locator('.grid-empty').boundingBox())!
      const grid = (await child.locator('.list-grid').boundingBox())!
      const headerHeight = (await child.locator('.ag-header').boundingBox())!.height
      const gutter = await page.evaluate(() =>
        parseFloat(
          getComputedStyle(document.documentElement).getPropertyValue('--density-grid-scrollbar'),
        ),
      )
      expect(
        Math.abs(
          empty.y +
            empty.height / 2 -
            (grid.y + headerHeight + (grid.height - headerHeight - gutter) / 2),
        ),
      ).toBeLessThanOrEqual(1)
      await capture(page, modal, 'empty', width)
      await close(modal)

      modal = await openChild(page, short)
      child = modal.locator('.child-card')
      const count = short.count
      expect(count).toBeGreaterThan(0)
      expect(count).toBeLessThan(10)
      const shortHeight = await checkRows(child, count)
      expect(Math.abs(shortHeight - tenHeight)).toBeLessThanOrEqual(1)
      await capture(page, modal, 'short', width)
      await close(modal)
    } finally {
      await owned.dispose()
    }
  })

  test(`Y 门户来源列表内嵌对象的子表 ${width}`, async ({ page }) => {
    test.setTimeout(90000)
    await login(page, width)
    const name = 'y_portal_' + randomUUID().replaceAll('-', '').slice(0, 16)
    const owned = ownedRecords(page)
    try {
      const [full] = await childRecords(page, owned, name, [25])
      const meta = await call(page, '/meta/sys_table')
      const data = await owned.create('sys_listdataconf', {
        name,
        sys_table_id: meta.id,
        columnmasks: '8',
        mainurl: '/object?table=sys_table&id=@ID@',
        maintarget: '_self',
        filter: JSON.stringify({ name: full.name }),
      })
      const ui = await owned.create('sys_listuiconf', {
        name,
        liststyle: 'TABLE',
        morestyle: 'BAR',
        pagesize: 10,
        columncount: 1,
      })
      await owned.create('sys_portal', { name, title: name, dataconf_id: data, listuiconf_id: ui })
      await menu(page, '门户')
      const portalSelect = page.locator('.portal-select')
      await expect(portalSelect.locator('input')).toBeEnabled()
      await portalSelect.click()
      await page.locator('.arco-select-option:visible').filter({ hasText: name }).click()
      await page
        .locator('.portal-card-footer')
        .getByRole('button', { name: '查看来源列表', exact: true })
        .click()
      const source = page.locator('.a-portal-source')
      await expect(source).toBeVisible()
      await expect(source).not.toHaveClass(/zoom-modal-enter-active/)
      await openRecord(source, full)
      const modal = await selectChild(page, full)
      const child = modal.locator('.child-card')
      await checkRows(child, 10)
      await capture(page, modal, 'portal-ten', width)
      await pageSize(child, 20)
      await checkRows(child, 20)
      await capture(page, modal, 'portal-twenty', width)
      await close(modal)
      // Returning from an object refreshes the source list; its close guard
      // deliberately rejects requests until that real query finishes.
      await expect(
        source.locator('.data-page-base > .data-table > .grid-card > .list-grid-container'),
      ).toHaveJSProperty('inert', false)
      await source
        .locator(':scope > .arco-modal-footer')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(source).toBeHidden()
    } finally {
      await owned.dispose()
    }
  })
}
