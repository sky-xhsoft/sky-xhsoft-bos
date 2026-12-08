import { expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'

/** Screenshot preparation: auto-expiring cards may already be gone when we dismiss them. */
export async function dismissNotifications(page: Page) {
  // Use the real close handlers on one live DOM snapshot, without waiting on a locator
  // whose card can finish its exit animation between enumeration and pointer action.
  await page.locator('.arco-notification-close-btn:visible').evaluateAll((buttons) => {
    for (const button of buttons) (button as HTMLElement).click()
  })
  await expect(page.locator('.arco-notification:visible')).toHaveCount(0)
}
