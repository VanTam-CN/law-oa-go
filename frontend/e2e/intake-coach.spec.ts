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

test('帮我查利冲逐项问案名和对方，证件只定位原生输入，取消零写入', async ({ page }) => {
  const writes = await enterCoach(page, 'talk')
  await send(page, '帮我查利冲')
  const questions = page.getByRole('region', { name: '补充利冲资料' })
  await questions.getByRole('textbox', { name: '案件名称是什么？' }).fill(title)
  await questions.getByRole('button', { name: '填入并继续' }).click()
  await expect(page.locator('#intake-title')).toHaveValue(title)
  await questions.getByRole('button', { name: '定位到我方当事人（客户）' }).click()
  await expect(page.locator('#intake-client')).toBeFocused()
  await selectIntakeOption(page.locator('#intake-client'), client)
  await questions.getByRole('textbox', { name: '对方当事人的全称是什么？' }).fill('合成对方公司')
  await questions.getByRole('button', { name: '填入并继续' }).click()
  await expect(page.locator('#intake-opponent')).toHaveValue('合成对方公司')
  await expect(questions.getByRole('textbox')).toHaveCount(0)
  await questions.getByRole('button', { name: '定位到对方身份标识' }).click()
  await expect(page.locator('#intake-opponent-identity-number')).toBeFocused()
  await page.locator('#intake-opponent-identity-number').fill('91310000TESTWORKFLOW01')
  await expect(questions).not.toContainText('91310000TESTWORKFLOW01')
  await questions.getByRole('button', { name: '取消本次利冲检查' }).click()
  await expect(questions).toHaveCount(0)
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

test('补齐资料自动核对当前对象，显式确认后才保存、确认事实并查利冲', async ({ page }) => {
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

  for (const change of ['争议日期改为2026年11月22日', '更正，我方代表被告。']) {
    await send(page, change)
    await page.getByRole('button', { name: '使用新值', exact: true }).click()
  }
  await page.locator('#intake-opponent').fill('')
  await send(page, '查利冲')
  await page.getByRole('textbox', { name: '对方当事人的全称是什么？' }).fill('合成对方公司')
  await page.getByRole('button', { name: '填入并继续' }).click()
  const review = page.getByRole('region', { name: '核对本次利冲检查' })
  for (const expected of [title, client, '合成对方公司', '2026-11-22', '我方代表被告', '尚未保存']) {
    await expect(review).toContainText(expected)
  }
  await expect(review).not.toContainText('91310000TESTWORKFLOW01')
  expect(writes).toEqual([])
  const [created, receipt] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname === intake),
    page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname.endsWith('/conflict-check')),
    review.getByRole('button', { name: '确认并查利冲' }).click(),
  ])
  expect(created.ok()).toBe(true)
  await expect(page.locator('.ant-message-success').filter({ hasText: '接案草稿已创建：' })).toBeVisible()
  expect(await page.getByText('原请求已保存，当前还有未保存修改。', { exact: true }).count()).toBe(0)
  const { data: draftReceipt } = await created.json()
  expect(draftReceipt.id).toBeTruthy()
  expect(receipt.ok()).toBe(true)
  expect(receipt.request().headers()['x-previous-check-id']).toBeUndefined()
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


test('确认后保存期间真正修改案名，保留编辑并停止当事人确认和检测', async ({ page }) => {
  const writes = await enterCoach(page, 'talk')
  await fillCaseDetails(page)
  await selectIntakeOption(page.locator('#intake-client'), client)
  await selectIntakeOption(page.getByRole('combobox', { name: '负责律师预览' }), '张律师 · 争议解决部')
  await send(page, '查利冲')
  let resume!: () => void
  const hold = new Promise<void>(resolve => { resume = resolve })
  await page.route('**/api/v1/case-intakes', async route => {
    if (route.request().method() === 'POST') await hold
    await route.fallback()
  })
  try {
    await Promise.all([
      page.waitForRequest(request => request.method() === 'POST' && new URL(request.url()).pathname === intake),
      page.getByRole('button', { name: '确认并查利冲' }).click(),
    ])
    await page.locator('#intake-title').fill('保存后新案名')
  } finally { resume() }
  await expect(page.getByText('原请求已保存，当前还有未保存修改。', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '保存并退出' })).toBeEnabled()
  await expect(page.locator('#intake-title')).toHaveValue('保存后新案名')
  expect(writes).toEqual(['POST ' + intake])
})

test('同案复查先核对回执，单次检测后重开逐张查看两个历史版本', async ({ page }) => {
  const writes = await enterCoach(page, 'talk')
  const draft = intake + '/801'
  const first = 'CCT_FIRST', second = 'CCT_SECOND'
  const firstRevision = '11111111-1111-4111-8111-111111111111'
  const secondRevision = '22222222-2222-4222-8222-222222222222'
  let latest = first
  const headers: Record<string, string>[] = []
  await page.route('**/api/v1/case-intakes**', async route => {
    const path = new URL(route.request().url()).pathname
    const ok = (data: unknown) => route.fulfill({ json: { success: true, data } })
    if (path === intake && route.request().method() === 'GET') return ok({ items: [{ id: 801, title }], total: 1 })
    if (path === draft && route.request().method() === 'GET') return ok({
      intake: { id: 801, title, intake_code: 'IN-801', created_by: 2, client_id: 1, case_type: 'civil', status: 'conflict_ready',
        metadata: { business_area: '公司与并购', sub_area: '投资与融资', conflict_check_id: latest } },
      revision: latest === first ? firstRevision : secondRevision, has_source_history: false, client: { name: client },
      opponent_party: { party_role: 'opposing_party', entity_name: '合成对方', identity_status: '已登记（受保护）' },
    })
    if (path === draft + '/conflict-check' && route.request().method() === 'POST') {
      headers.push(route.request().headers())
      latest = second
      return ok({ intake_id: '801', revision: secondRevision, taskId: second,
        result: { checkId: second, decision: { status: 'REVIEW_REQUIRED', coverageStatus: 'COMPLETE' } } })
    }
    if (path === draft + '/conflict-history') return ok({ records: [
      { check_id: second, intake_revision: firstRevision, status: 'COMPLETED' },
      { check_id: first, intake_revision: 'legacy-801', status: 'COMPLETED' },
    ] })
    return route.abort()
  })
  await page.route('**/api/v1/conflict/tasks/*/result', route => {
    const id = new URL(route.request().url()).pathname.split('/').at(-2)
    return route.fulfill({ json: { data: { task: { intakeId: '801', taskId: id, checkId: id, status: 'COMPLETED' },
      result: { checkId: id, decision: { status: id === first ? 'CLEAR' : 'REVIEW_REQUIRED', coverageStatus: id === first ? 'COMPLETE' : 'COVERAGE_LIMITED',
        coverageNotice: '本次已覆盖律所登记的数据源', recommendation: '请核准相关主体角色' } } } } })
  })
  const projectedNotes = '复核结论已形成；涉及历史事项的依据仅向获授权核查人披露。'
  let reviewedId = first
  await page.route('**/api/v1/conflict/tasks/CCT_SECOND/review', route => route.fulfill({
    json: { success: true, data: { id: 19, checkId: reviewedId, decision: 'insufficient_information',
      reviewerName: '独立核查人', createdAt: '2026-12-05T09:00:00Z', notes: projectedNotes } },
  }))
  const open = async () => {
    await page.getByRole('button', { name: '打开服务端草稿' }).click()
    await page.getByRole('button', { name: title, exact: true }).click()
    await expect(page.getByText('当前草稿 · IN-801', { exact: true })).toBeVisible()
  }
  await open()
  const confirm = page.getByRole('button', { name: '确认并再次查利冲' })
  await send(page, '帮我再查一次利冲')
  await expect(confirm).toBeVisible()
  await page.getByRole('button', { name: '取消本次利冲检查' }).click()
  await page.locator('#intake-title').fill('修改过的案名')
  await send(page, '帮我再查一次利冲')
  await expect(confirm).toHaveCount(0)
  await page.locator('#intake-title').fill(title)
  await send(page, '帮我再查一次利冲')
  await expect(page.getByText('历史决策：上次检测未发现可识别冲突')).toBeVisible()
  expect(writes).toEqual([])
  await confirm.click()
  await expect(page.getByRole('button', { name: '保存并退出' })).toBeEnabled()
  expect(headers).toEqual([expect.objectContaining({ 'x-intake-revision': firstRevision, 'x-previous-check-id': first })])
  // The new receipt is also the previous receipt for a later request in this same editor.
  await send(page, '帮我再查一次利冲')
  await expect(page.getByText('历史决策：待独立人工复核')).toBeVisible()
  await page.getByRole('button', { name: '取消本次利冲检查' }).click()
  await page.reload()
  await open()
  await page.getByRole('button', { name: '查看历次检测回执' }).click()
  const history = page.getByRole('region', { name: '历次检测回执' })
  await history.getByRole('button', { name: '查看回执 ' + second }).click()
  await expect(history).toContainText('历史决策：待独立人工复核')
  await history.getByRole('button', { name: '查看回执 ' + first }).click()
  await expect(history).toContainText('历史决策：上次检测未发现可识别冲突')
  await send(page, '帮我处理这次利冲复核')
  const review = page.getByRole('region', { name: '本次利冲复核' })
  await expect(review).toContainText(second)
  await expect(review).toContainText('本次已覆盖律所登记的数据源')
  await expect(review).toContainText('请核准相关主体角色')
  await expect(review.getByRole('list', { name: '建议人工核对' })).toContainText('调卷')
  await expect(review).not.toContainText(projectedNotes)
  await review.getByRole('link', { name: '进入本次原生复核' }).click()
  await expect(page).toHaveURL(url => url.pathname === '/conflict' && url.searchParams.get('task_id') === second && url.searchParams.get('intake_id') === '801')
  const detail = page.getByRole('dialog', { name: '冲突检测详情' })
  await expect(detail.getByRole('heading', { name: '人工复核记录' })).toBeVisible()
  await expect(detail.getByRole('alert')).toContainText('读取本次复核意见失败')
  await expect(detail.getByText(projectedNotes)).toHaveCount(0)
  reviewedId = second
  await detail.getByRole('button', { name: '重试读取意见' }).click()
  await expect(detail.getByText(projectedNotes, { exact: true })).toBeVisible()
  await expect(detail.getByText('信息不足', { exact: true })).toBeVisible()
  await expect(detail.getByRole('button', { name: '提交人工复核结论' })).toHaveCount(0)
  await expect(detail.getByRole('button', { name: '发起冲突审批' })).toHaveCount(0)
  await page.goto('/case/create?coach=talk')
  await open()
  await send(page, '帮我处理这次利冲复核')
  await expect(review).toContainText(projectedNotes)
  await expect(review).toContainText('已记录意见：信息不足')
  expect(writes).toEqual(['POST ' + draft + '/conflict-check'])
})

test('独审：已开页面期间服务端完成另一次检测', async ({ page }) => {
  const writes = await enterCoach(page, 'talk')
  const draft = intake + '/801'
  const first = 'CCT_FIRST', second = 'CCT_SECOND'
  const firstRevision = '11111111-1111-4111-8111-111111111111'
  const secondRevision = '22222222-2222-4222-8222-222222222222'
  let latest = first
  let returnedId = 801
  let denyRead = false
  const readResults: string[] = []
  await page.route('**/api/v1/case-intakes**', async route => {
    const path = new URL(route.request().url()).pathname
    const ok = (data: unknown) => route.fulfill({ json: { success: true, data } })
    if (path === intake && route.request().method() === 'GET') return ok({ items: [{ id: 801, title }], total: 1 })
    if (path === draft && denyRead) return route.fulfill({ status: 403, json: { success: false } })
    if (path === draft && route.request().method() === 'GET') return ok({
      intake: { id: returnedId, title, intake_code: 'IN-801', created_by: 2, client_id: 1, case_type: 'civil', status: 'conflict_ready',
        metadata: { business_area: '公司与并购', sub_area: '投资与融资', conflict_check_id: latest } },
      revision: latest === first ? firstRevision : secondRevision, has_source_history: false, client: { name: client },
      opponent_party: { party_role: 'opposing_party', entity_name: '合成对方', identity_status: '已登记（受保护）' },
    })
    return route.abort()
  })
  await page.route('**/api/v1/conflict/tasks/*/result', route => {
    const id = new URL(route.request().url()).pathname.split('/').at(-2)!
    readResults.push(id)
    return route.fulfill({ json: { data: { task: { intakeId: '801', taskId: id, checkId: id, status: 'COMPLETED' },
      result: { checkId: id, decision: { status: id === first ? 'CLEAR' : 'REVIEW_REQUIRED', coverageStatus: id === first ? 'COMPLETE' : 'COVERAGE_LIMITED',
        coverageNotice: '本次已覆盖律所登记的数据源', recommendation: '请核准相关主体角色' } } } } })
  })
  await page.route('**/api/v1/conflict/tasks/*/review', route => route.fulfill({ json: { success: true, data: null } }))
  await page.getByRole('button', { name: '打开服务端草稿' }).click()
  await page.getByRole('button', { name: title, exact: true }).click()
  await expect(page.getByText('当前草稿 · IN-801', { exact: true })).toBeVisible()

  latest = second
  const command = '帮我处理这次利冲复核'
  await send(page, command)
  const link = page.getByRole('link', { name: '进入本次原生复核' })
  await expect(link).toBeVisible()
  expect(new URL((await link.getAttribute('href'))!, page.url()).searchParams.get('task_id'), '服务器当前回执应为第二张').toBe(second)

  returnedId = 802
  await send(page, command)
  await expect(page.getByRole('status').filter({ hasText: '无法核实当前草稿的回执' })).toBeVisible()
  await expect(link).toHaveCount(0)
  returnedId = 801
  denyRead = true
  await send(page, command)
  await expect(page.getByRole('status').filter({ hasText: '无法核实当前草稿的回执' })).toBeVisible()
  await expect(link).toHaveCount(0)
  expect(readResults).toEqual([second])
  expect(writes).toEqual([])
})
