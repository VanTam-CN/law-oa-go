import { expect, test } from '@playwright/test'
import { seedAuthenticatedUser } from './utils/test-helpers'

for (const viewport of [
  { width: 360, height: 640 },
  { width: 1440, height: 900 },
]) {
  test(`${viewport.width}px 首屏输入，补充后选择字段带入全新原生表单`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await seedAuthenticatedUser(page)
    const title = '工程款争议'
    const initial = '原拟名工程款争议，已交付验收。诉讼地不是广州。'
    const extra = '更正：旧案名作废，仍在验收中。'
    const requests: unknown[] = []
    const writes: string[] = []
    page.on('request', (request) => {
      if (
        request.method() !== 'GET' &&
        new URL(request.url()).pathname.startsWith('/api/v1/case-intakes')
      )
        writes.push(request.url())
    })
    await page.route('**/api/v1/case-intake-assist/model-settings', (route) =>
      route.fulfill({
        json: { success: true, data: { configured: true, version: 'v1', model: '模拟模型' } },
      }),
    )
    await page.route('**/api/v1/case-intake-assist/intake-preview', (route) => {
      expect(route.request().method()).toBe('POST')
      requests.push(route.request().postDataJSON())
      const excerpt = requests.length === 1 ? '已交付验收' : '仍在验收中'
      return route.fulfill({
        json: {
          success: true,
          data: {
            fields: [
              { key: 'title', value: title, quote: title },
              { key: 'description', value: excerpt, quote: excerpt },
              { key: 'jurisdiction', value: '广州', quote: '诉讼地不是广州' },
            ],
            questions: ['争议发生在哪一天？'],
          },
        },
      })
    })
    await page.goto('/assistant')
    const input = page.getByRole('textbox', { name: '初始陈述' })
    const generate = page.getByRole('button', { name: '生成接案预览' })
    await expect(input).toBeInViewport({ ratio: 1 })
    await expect(generate).toBeInViewport({ ratio: 1 })
    await input.click()
    await expect(input).toBeFocused()
    await input.fill(initial)
    await generate.click()
    await expect(page.getByRole('heading', { name: '待确认问题' })).toBeVisible()
    const fillNew = page.getByRole('button', { name: '填入新建接案表单' })
    const description = page.getByRole('checkbox', { name: '案情摘要' })
    await expect(page.getByText(/勾选已核对的字段/)).toBeVisible()
    await expect(page.locator('input[data-field]:checked')).toHaveCount(0)
    await expect(fillNew).toBeDisabled()
    await description.check()
    await expect(fillNew).toBeEnabled()
    await page.getByRole('button', { name: '补充陈述' }).click()
    await expect(page.getByRole('checkbox')).toHaveCount(0)
    await page.getByRole('textbox', { name: '补充陈述 1' }).fill(extra)
    await generate.click()
    await expect(page.locator('blockquote').filter({ hasText: '仍在验收中' })).toContainText(
      '陈述 2',
    )
    await expect(page.locator('input[data-field]:checked')).toHaveCount(0)
    await expect(fillNew).toBeDisabled()
    await description.check()
    await fillNew.click()
    await expect(page).toHaveURL(/\/case\/create$/)
    await expect(page.locator('#intake-description')).toHaveValue('仍在验收中')
    await expect(page.locator('#intake-title')).toHaveValue('')
    await expect(page.locator('#intake-jurisdiction')).toHaveValue('')
    expect(requests).toEqual([
      { saved_model_version: 'v1', statements: [initial] },
      { saved_model_version: 'v1', statements: [initial, extra] },
    ])
    expect(writes).toEqual([])
  })
}
