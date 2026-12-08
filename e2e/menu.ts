import { expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'

// Category headings are now a single-open accordion. Navigate through the visible
// heading instead of relying on every menu leaf being expanded on login.
export async function revealMenu(page: Page, target: string) {
  const response = await page.request.get('/api/menu')
  expect(response.ok()).toBeTruthy()
  const items = (await response.json()) as {
    table: string
    label: string
    subsystem_id: number
    category_id: number
    module: number
  }[]
  const item = items.find((m) => m.table === target || m.label === target)
  if (!item) throw new Error(`Menu entry not found: ${target}`)
  const mobile = page.getByRole('button', { name: '展开菜单', exact: true })
  async function openSidebar() {
    if ((await mobile.isVisible()) && !(await page.locator('.sidebar.opened').count()))
      await mobile.click()
  }
  await openSidebar()
  const leaf = page.locator(`aside [data-table="${item.table}"]`).last()
  if (await leaf.isVisible()) return
  const heading = page.locator(`[data-menu-groups~="${item.subsystem_id}-${item.category_id}"]`)
  // A menu of another top-level module (e.g. 客户关系): switch to that module first.
  if (!(await heading.isVisible())) {
    const close = page.getByRole('button', { name: '关闭菜单', exact: true })
    if (await close.isVisible()) await close.press('Enter')
    const navigation = await page.request.get('/api/b/navigation')
    const modules = (await navigation.json()).modules as { id: number; name: string }[]
    const module = modules.find((m) => m.id === item.module)
    if (module) await page.getByRole('button', { name: module.name, exact: true }).first().click()
    await openSidebar()
    await expect(heading).toBeVisible()
    if (await leaf.isVisible()) return
  }
  await heading.click()
  // A configured nested category may also have been explicitly collapsed.
  const nested = leaf.locator('xpath=ancestor::div[contains(@class,"arco-menu-inline")][1]')
  if (!(await leaf.isVisible()) && (await nested.count()))
    await nested.locator(':scope > .arco-menu-inline-header').click()
  await expect(leaf).toBeVisible()
}

// Selecting a subsystem lands on its overview page; tests that work on the
// 表 list open it explicitly from the sidebar.
export async function openTables(page: Page) {
  await clickMenu(page, 'sys_table')
}

// Reveal and click a sidebar entry. A remembered accordion state can still be animating
// when the group header is clicked, collapsing the group again; reveal once more and retry.
export async function clickMenu(page: Page, table: string) {
  const leaf = page.locator(`aside [data-table="${table}"]`).last()
  for (let attempt = 0; ; attempt++) {
    await revealMenu(page, table)
    try {
      await leaf.click({ timeout: 3000 })
      return
    } catch (error) {
      if (attempt >= 2) throw error
    }
  }
}
