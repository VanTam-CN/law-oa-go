import { expect, test } from '@playwright/test'
import { seedAuthenticatedUser } from './utils/test-helpers'

for (const viewport of [
  { width: 360, height: 640 },
  { width: 1440, height: 900 },
]) {
  test(`${viewport.width}px 首屏可点击输入框并发送，两轮请求沿用同一对话`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await seedAuthenticatedUser(page)
    const requests: unknown[] = []
    const first = '首次访谈需要哪些材料？'
    const reply = '请先整理合同与付款凭证。'
    const next = '付款凭证需要哪些信息？'
    await page.route('**/api/v1/case-intake-assist/model-settings', (route) =>
      route.fulfill({
        json: { success: true, data: { configured: true, model: '模拟模型', version: 'v1' } },
      }),
    )
    await page.route('**/api/v1/case-intake-assist/chat', (route) => {
      expect(route.request().method()).toBe('POST')
      requests.push(route.request().postDataJSON())
      return route.fulfill({
        json: {
          success: true,
          data: { reply: requests.length === 1 ? reply : '请核对日期、金额及双方账户。' },
        },
      })
    })
    await page.goto('/assistant')
    const editor = page.getByRole('textbox', { name: '你的问题' })
    const send = page.getByRole('button', { name: '发送消息' })
    const welcome = page.getByRole('heading', { name: '今天，想先聊聊哪段案情？' })
    await expect(welcome).toBeInViewport({ ratio: 1 })
    await expect(editor).toBeInViewport({ ratio: 1 })
    await expect(send).toBeInViewport({ ratio: 1 })
    await expect(page.getByText('Ctrl / ⌘ + Enter 发送')).toBeInViewport({ ratio: 1 })
    await expect(page.getByText('当前模型 · 模拟模型')).toBeVisible()
    await page.screenshot({ path: test.info().outputPath('welcome.png'), animations: 'disabled' })
    const point = await editor.boundingBox()
    if (!point) throw new Error('找不到首屏输入框')
    await page.mouse.click(point.x + point.width / 2, point.y + point.height / 2)
    await expect(editor).toBeFocused()
    await page.getByRole('button', { name: '准备首次访谈' }).click()
    await expect(editor).toHaveValue(/首次接案访谈提纲/)
    await editor.fill(first)
    await send.click()
    await expect(page.getByRole('log')).toContainText(reply)
    await expect(welcome).toHaveCount(0)
    await expect(page.getByRole('region', { name: '常用起手问题' })).toHaveCount(0)
    await page.screenshot({ path: test.info().outputPath('conversation.png'), animations: 'disabled' })
    const followUp = page.getByRole('textbox', { name: '继续追问' })
    await followUp.fill(next)
    await followUp.press('Control+Enter')
    await expect(page.getByRole('log')).toContainText('请核对日期、金额及双方账户。')
    const user = { role: 'user', content: first }
    expect(requests).toEqual([
      { saved_model_version: 'v1', messages: [user] },
      {
        saved_model_version: 'v1',
        messages: [user, { role: 'assistant', content: reply }, { role: 'user', content: next }],
      },
    ])
  })
}
