import { expect, type Locator } from '../web/node_modules/@playwright/test/index.mjs'

/** Assert actual layout as well as DOM/tab order, without depending on writable buttons. */
export async function expectDetailToolbar(child: Locator, width: number) {
  const toolbar = child.locator('.template-toolbar')
  await expect(toolbar).toHaveClass(/toolbar-detail/)
  const record = toolbar.locator('.toolbar-record-actions')
  const query = toolbar.locator('.toolbar-query-actions')
  expect(await record.evaluate((el) => el === el.parentElement?.firstElementChild)).toBe(true)
  expect(await record.evaluate((el) => el.nextElementSibling?.className)).toBe(
    'toolbar-query-actions',
  )
  await expect(record.getByRole('button', { name: '刷新', exact: true })).toBeEnabled()
  for (const name of ['查找', '配置', '☆ 收藏夹'])
    await expect(query.getByRole('button', { name, exact: true })).toBeEnabled()
  await expect(query.locator('.b-action-bar, .edit-mode-toggle')).toHaveCount(0)
  await expect(child.locator('.list-footer .edit-mode-toggle')).toHaveCount(0)
  const left = (await record.boundingBox())!
  const right = (await query.boundingBox())!
  if (width === 390 || right.y >= left.y + left.height - 1)
    expect(right.y).toBeGreaterThanOrEqual(left.y + left.height - 1)
  else expect(right.x).toBeGreaterThanOrEqual(left.x + left.width - 1)
  for (const area of [toolbar, record, query]) {
    expect(await area.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    const bounds = (await area.boundingBox())!
    expect(bounds.x).toBeGreaterThanOrEqual(0)
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(width)
  }
}
