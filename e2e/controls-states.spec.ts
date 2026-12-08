import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'
for (const width of [1440, 390]) {
  test(`W 六类选择控件状态与键盘 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await page.route('**/api/data/sys_limitvalue?*', async (route) => {
      const group = JSON.parse(
        new URL(route.request().url()).searchParams.get('filter')!,
      ).sys_limitvalue_group_id
      const keys =
        group === 990001 ? ['A', 'B', 'C'] : ['A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I']
      await route.fulfill({
        json: {
          rows: keys.map((value, i) => ({
            id: i + 1,
            value,
            description: '选项' + value,
            isactive: 'Y',
          })),
          total: keys.length,
        },
      })
    })
    await page.route('**/api/references/990003?*', (route) =>
      route.fulfill({
        json: [
          { id: 7, label: '系统管理' },
          { id: 8, label: '智能办公' },
        ],
      }),
    )
    await page.goto('/test-fixtures/w-controls.html')
    const form = page.locator('.object-card').first()
    await expect(form.locator('[data-field-key="radio"] input[value="A"]')).toBeChecked()
    await form.locator('[data-field-key="radio"] input[value="A"]').focus()
    await page.keyboard.press('ArrowRight')
    await expect(form.locator('[data-field-key="radio"] input[value="B"]')).toBeChecked()
    const checkbox = form.locator('[data-field-key="check"] input')
    await checkbox.focus()
    await checkbox.press('Space')
    await expect(checkbox).not.toBeChecked()
    await checkbox.press('Space')
    await expect(checkbox).toBeChecked()
    await expect(
      form.locator('[data-field-key="checks"] .arco-checkbox-indeterminate'),
    ).toBeVisible()
    await expect(page.locator('.field-readonly input')).toHaveCount(0)
    const tagPositions = await form
      .locator('[data-field-key="multi"] .arco-select-view-tag')
      .evaluateAll((tags) =>
        tags
          .filter((tag) => tag.getClientRects().length)
          .map((tag) => tag.getBoundingClientRect().top),
      )
    expect(Math.max(...tagPositions) - Math.min(...tagPositions)).toBeLessThan(1)
    const folding = form.locator('[data-field-key="multi"] .arco-select-view-tag:visible').last()
    const foldingBox = await folding.boundingBox()
    expect(foldingBox!.width).toBeGreaterThanOrEqual(24)
    expect(await folding.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
      .toBe(0)
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/W-ctl-states-${width}.png`,
      fullPage: true,
      animations: 'disabled',
    })
    await form.locator('[data-field-key="multi"] .arco-select-view').click()
    await expect(page.locator('.option-select-footer')).toBeVisible()
    await expect(page.locator('.option-select-footer')).toContainText('已选 4')
    await page.screenshot({
      path: `${process.env.VERIFY_DIR}/W-ctl-04-open-${width}.png`,
      fullPage: true,
      animations: 'disabled',
    })
  })
}
