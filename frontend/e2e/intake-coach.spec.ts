import { expect, test, type Page } from '@playwright/test'
import { login, selectIntakeOption } from './utils/test-helpers'

const client = '上海示例科技有限公司'
const title = '合成游戏素材争议'
const intake = '/api/v1/case-intakes'

test.use({ serviceWorkers: 'block' })

// Count attempts before the API mocks respond, including requests the server would reject.
async function enterCoach(page: Page, mode: 'guide' | 'talk') {
  await login(page, 'lawyer')
  const writes: string[] = []
  page.on('request', request => {
    if (!['GET', 'HEAD', 'OPTIONS'].includes(request.method())) {
      writes.push(request.method() + ' ' + new URL(request.url()).pathname)
    }
  })
  await page.goto('/assistant')
  const link = page.getByRole('link', { name: mode === 'guide' ? '带我接案' : '描述案情，帮我办理', exact: true })
  const target = '/case/create?coach=' + mode
  await expect(link).toHaveAttribute('href', target)
  await link.click()
  await expect(page).toHaveURL(url => url.pathname + url.search === target)
  await expect(page.locator(mode === 'guide' ? '#intake-coach-guide' : '#intake-coach-assist')).toHaveAttribute('aria-pressed', 'true')
  return writes
}

async function send(page: Page, text: string) {
  await page.locator('#intake-coach-command').fill(text)
  await page.locator('#intake-coach-send').click()
}

test('教我办先定位客户，切换帮我办后只回填已核对的字段', async ({ page }) => {
  const writes = await enterCoach(page, 'guide')
  const locate = page.locator('#intake-coach-locate')
  await expect(locate).toContainText('客户')
  await locate.click()
  await expect(page.locator('#intake-client')).toBeFocused()
  await selectIntakeOption(page.locator('#intake-client'), client)
  await page.locator('#intake-coach-next').click()
  await expect(page.locator('#intake-title')).toBeFocused()
  await page.locator('#intake-title').fill(title)
  await page.locator('#intake-description').fill('手填摘要')
  await page.locator('#intake-coach-assist').click()
  await expect(page.locator('#intake-coach-assist')).toHaveAttribute('aria-pressed', 'true')
  const selectedClient = page.locator('.ant-select').filter({ has: page.locator('#intake-client') }).locator('.ant-select-selection-item')
  await expect(selectedClient).toHaveText(client)
  await expect(page.locator('#intake-title')).toHaveValue(title)
  await expect(page.locator('#intake-description')).toHaveValue('手填摘要')

  const matter = '甲诉乙游戏侵权'
  await send(page, matter)
  await expect(page.locator('#intake-coach-command')).toHaveAccessibleName('你代表哪一方？')
  await send(page, '我代表原告')
  const review = page.getByRole('region', { name: '核对原值和候选' })
  await expect(review.locator('[data-coach-field="title"]')).toContainText(title)
  const summary = review.locator('[data-coach-field="description"]')
  await expect(summary).toContainText('手填摘要')
  await expect(summary).toContainText(matter)
  await expect(page.locator('#intake-description')).toHaveValue('手填摘要')
  await summary.getByRole('checkbox').check()
  await page.locator('#intake-coach-apply').click()
  await expect(page.locator('#intake-description')).toHaveValue(matter)
  await expect(page.locator('#intake-title')).toHaveValue(title)
  await expect(selectedClient).toHaveText(client)
  expect(writes).toEqual([])
})

test('帮我办查利冲时，缺项在原生表单提示，零模型和正式写入', async ({ page }) => {
  const writes = await enterCoach(page, 'talk')
  await send(page, '查利冲')
  const missing = page.getByRole('region', { name: '当前草稿利冲检查' }).getByRole('alert')
  await expect(missing).toContainText('案件名称')
  await expect(missing).toContainText('对方当事人')
  await expect(page.getByText(/接案草稿已创建/)).toHaveCount(0)
  expect(writes).toEqual([])
})

async function fillCaseDetails(page: Page) {
  await page.locator('#intake-title').fill(title)
  await page.locator('#intake-opponent').fill('合成对方公司')
  await page.locator('#intake-opponent-identity-number').fill('91310000TESTWORKFLOW01')
  await selectIntakeOption(page.locator('#intake-case-type'), '商事诉讼')
  await selectIntakeOption(page.locator('#intake-business-area'), '公司与并购')
  await selectIntakeOption(page.locator('#intake-sub-area'), '投资与融资')
}

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`缺项清单定位与返回对话，齐备后询问仍只读（${viewport.width}×${viewport.height}）`, async ({ page }) => {
    await page.setViewportSize(viewport)
    const writes = await enterCoach(page, 'talk')
    await fillCaseDetails(page)
    await send(page, '还差什么')

    const list = page.getByRole('region', { name: '利冲检查下一步' })
    const items = list.locator('[data-coach-missing]')
    const command = page.locator('#intake-coach-command')
    const back = list.getByRole('button', { name: '返回对话', exact: true })
    const fields = [
      { key: 'client', label: '客户', value: client },
      { key: 'lawyer', label: '负责律师', value: '张律师 · 争议解决部' },
    ]
    await expect(items).toHaveCount(fields.length)
    for (const { key, label, value } of fields) {
      const item = list.getByRole('button', { name: new RegExp(label) })
      await item.click()
      const control = page.locator('#intake-' + key)
      await expect(control).toBeFocused()
      await expect(control).toBeInViewport()
      await selectIntakeOption(control, value)
      await expect(list).toBeVisible()
      await expect(item).toHaveCount(0)
      await expect(back).toBeInViewport()
      await back.click()
      await expect(command).toBeFocused()
      await expect(command).toBeInViewport()
    }
    await send(page, '还差什么')
    await expect(command).toHaveValue('')
    await expect(list).toContainText('必填信息已齐')
    await expect(items).toHaveCount(0)
    expect(writes).toEqual([])
  })
}

test('资料齐全时忽略否定和转述，明确查利冲才写入并在当前表单展示回执', async ({ page }) => {
  const writes = await enterCoach(page, 'talk')
  await fillCaseDetails(page)
  await selectIntakeOption(page.locator('#intake-client'), client)
  await selectIntakeOption(page.getByRole('combobox', { name: '负责律师预览' }), '张律师 · 争议解决部')

  for (const text of ['不要保存', '对方说：查利冲']) {
    await send(page, text)
    await expect(page.locator('#intake-coach-status')).toContainText('请明确要执行的动作')
    await expect(page.locator('#intake-coach-command')).toHaveValue(text)
    expect(writes).toEqual([])
  }

  const [created, receipt] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname === intake),
    page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname.endsWith('/conflict-check')),
    send(page, '查利冲'),
  ])
  expect(created.ok()).toBe(true)
  const { data: draftReceipt } = await created.json()
  expect(draftReceipt.id).toBeTruthy()
  expect(receipt.ok()).toBe(true)
  const { data } = await receipt.json()
  expect(data.checkId).toBeTruthy()
  await expect(page).toHaveURL(url => url.pathname === '/case/create')
  const draft = page.locator('.batch-intake-draft-summary')
  await expect(draft).toContainText(draftReceipt.intake_code)
  await expect(draft).toContainText(title)
  await expect(draft).toContainText(client)
  await expect(draft).toContainText('合成对方公司')
  await expect(page.getByRole('row').filter({ has: page.getByRole('cell', { name: '检测结果', exact: true }) })).toContainText('处置状态')
  await expect(page.getByText('检测任务编号：' + data.checkId, { exact: true })).toBeVisible()
  const savedDraft = intake + '/' + draftReceipt.id
  expect(writes).toEqual(['POST ' + intake, 'POST ' + savedDraft + '/facts-confirmation', 'POST ' + savedDraft + '/conflict-check'])
})
