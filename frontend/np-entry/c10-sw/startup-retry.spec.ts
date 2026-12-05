import { expect, test } from '@playwright/test'
import { seedAuthenticatedUser } from '../../e2e/utils/test-helpers'

test('正常挂载和旧 service worker 的 HOLD 都会移除启动提示', async ({ page }) => {
  await page.goto('/login')
  await expect(page.getByPlaceholder('账号或邮箱')).toBeVisible()
  const hint = page.locator('#startup-recovery')
  await expect(hint).toHaveCount(0)
  await page.evaluate(() => navigator.serviceWorker.register('/prod-old-service-worker.js').then(() => undefined))
  const hold = page.locator('[data-np-sw-hold="blocked"]')
  await expect(hold).toBeVisible()
  await page.reload()
  await expect(hold).toContainText('请使用经核对的新浏览器配置')
  await expect(hint).toHaveCount(0)
})

for (const failure of ['挂起', '阻断']) {
  test(`入口脚本${failure}后可原位重新加载接案页`, async ({ page }) => {
    const writes: string[] = []
    page.on('request', request => {
      if (!['GET', 'HEAD', 'OPTIONS'].includes(request.method())) writes.push(request.method() + ' ' + request.url())
    })
    await seedAuthenticatedUser(page)
    const target = '/case/create?coach=talk'
    const documents: string[] = []
    page.on('request', request => {
      if (request.isNavigationRequest() && request.frame() === page.mainFrame()) {
        const url = new URL(request.url())
        documents.push(request.method() + ' ' + url.pathname + url.search)
      }
    })
    let attempts = 0
    await page.route(/\/assets\/index-[^/]+\.js$/, route => {
      if (++attempts > 1) return route.continue()
      if (failure === '阻断') return route.abort('failed')
      // Leave the first request pending until the browser navigates away.
    })
    await page.goto(target, { waitUntil: 'commit' })
    const hint = page.locator('#startup-recovery')
    await expect(hint).toBeAttached()
    await expect(hint).toBeHidden()
    const retry = page.getByRole('button', { name: '重新加载当前页' })
    await expect(retry).toBeVisible()
    expect(documents).toEqual(['GET ' + target])
    if (failure === '挂起') {
      await page.keyboard.press('Tab')
      await expect(retry).toBeFocused()
      await page.keyboard.press('Enter')
    } else {
      await retry.click()
    }
    await expect(page.locator('#intake-coach-assist')).toHaveAttribute('aria-pressed', 'true')
    await expect(page).toHaveURL(url => url.pathname + url.search === target)
    await expect(hint).toHaveCount(0)
    expect(attempts).toBe(2)
    expect(documents).toEqual(['GET ' + target, 'GET ' + target])
    expect(writes).toEqual([])
  })
}
