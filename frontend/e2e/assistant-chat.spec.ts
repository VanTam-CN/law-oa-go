import { expect, test } from '@playwright/test'
import { seedAuthenticatedUser } from './utils/test-helpers'

for (const viewport of [
  { width: 360, height: 640 },
  { width: 1440, height: 900 },
]) {
  test(`${viewport.width}px 主动首问、短答、代表方改口与确认字段带入新表单`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await seedAuthenticatedUser(page)
    const first = '甲诉乙侵权，原案名为侵权争议，签约地广州。'
    const rep = '我代表甲（原告）。'
    const corrected =
      viewport.width === 360 ? '更正，我方代表虚构乙沙社（被告）。' : '刚才说反了，我们代理被告。'
    const extra = corrected + '另有一份证据。'
    const place = '诉讼地是否已经确定？'
    const next = '争议发生在哪一天？'
    const requests: unknown[] = []
    const writes: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && new URL(r.url()).pathname.startsWith('/api/v1/case-intakes'))
        writes.push(r.url())
    })
    await page.route('**/api/v1/case-intake-assist/model-settings', (r) =>
      r.fulfill({
        json: { success: true, data: { configured: true, model: '模拟模型', version: 'v1' } },
      }),
    )
    await page.route('**/api/v1/case-intake-assist/intake-preview', (r) => {
      expect(r.request().method()).toBe('POST')
      requests.push(r.request().postDataJSON())
      return r.fulfill({
        json: {
          success: true,
          data: {
            fields:
              requests.length === 1
                ? [{ key: 'title', value: '侵权争议', quote: '侵权争议' }]
                : requests.length === 2
                  ? [{ key: 'jurisdiction', value: '广州', quote: '广州' }]
                  : [],
            questions: [requests.length === 1 ? place : next],
          },
        },
      })
    })
    await page.goto('/assistant')
    await expect(page.getByRole('link', { name: '带我接案' })).toHaveAttribute('href', '/case/create?coach=guide')
    await expect(page.getByRole('link', { name: '描述案情，帮我办理' })).toHaveAttribute('href', '/case/create?coach=talk')
    await page.getByRole('link', { name: '只整理案情原文' }).click()
    const initial = page.locator('#intake-statement-0')
    const start = page.getByRole('button', { name: '开始接案问答' })
    await expect(initial).toBeInViewport({ ratio: 1 })
    await expect(start).toBeInViewport({ ratio: 1 })
    await initial.click()
    await expect(initial).toBeFocused()
    await initial.fill(first)
    await start.click()
    await expect(page.locator('#intake-question')).toHaveText('你代表哪一方？')
    expect(requests).toEqual([])
    async function answer(value: string) {
      await page.locator('#intake-answer').fill(value)
      await page.locator('#intake-submit-answer').click()
    }
    await answer(rep)
    await expect(page.locator('#intake-question')).toHaveText(place)
    await expect(page.locator('[data-confirmed="representationNote"]')).toContainText(rep)
    await expect(page.locator('input[data-field="title"]')).not.toBeChecked()
    await page.locator('input[data-field="title"]').check()
    await answer('广州')
    await expect(page.locator('#intake-question')).toHaveText(next)
    await expect(page.locator('input[data-field="title"]')).toBeChecked()
    await expect(page.locator('input[data-field="jurisdiction"]')).not.toBeChecked()
    await expect(
      page.locator('.ip-field:has(input[data-field="jurisdiction"]) blockquote small'),
    ).toHaveText('陈述 3 · 原文')
    await answer(extra)
    const conflict = page.locator('[data-conflict="representationNote"]')
    await expect(conflict).toContainText(rep)
    await expect(conflict).toContainText(corrected)
    await expect(conflict).not.toContainText('一份证据')
    await expect(page.locator('#intake-fill-new')).toBeDisabled()
    await page.locator('[data-use-new="representationNote"]').click()
    await page.locator('#intake-fill-new').click()
    await expect(page).toHaveURL(/\/case\/create$/)
    await expect(page.locator('#intake-title')).toHaveValue('侵权争议')
    await expect(page.locator('#intake-jurisdiction')).toHaveValue('')
    await expect(page.locator('#intake-representation-note')).toHaveValue(corrected)
    await expect(page.getByText('选择数据库客户', { exact: true }).first()).toBeVisible()
    expect(requests).toEqual([
      { saved_model_version: 'v1', statements: [first, rep], prompts: ['', '你代表哪一方？'] },
      {
        saved_model_version: 'v1',
        statements: [first, rep, '广州'],
        prompts: ['', '你代表哪一方？', place],
      },
      {
        saved_model_version: 'v1',
        statements: [first, rep, '广州', extra],
        prompts: ['', '你代表哪一方？', place, next],
      },
    ])
    expect(writes).toEqual([])
  })
}
