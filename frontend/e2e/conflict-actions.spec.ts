import { expect, Page, test } from '@playwright/test'
import { selectIntakeOption, seedAuthenticatedUser, waitForAppShell, waitForPageLoad } from './utils/test-helpers'

type Scenario =
  | 'WAIVED'
  | 'CLEAR'
  | 'BLOCKED'
  | 'STALE'
  | 'COMPLETE_EVIDENCE'
  | 'PRINT_ESCAPED'
  | 'ASSIGNED_APPROVAL'

const scenarioItems: Record<Scenario, Record<string, any>> = {
  WAIVED: {
    id: 'qa-waived',
    title: '已批准豁免测试案件',
    client_name: '云帆科技有限公司',
    status: 'COMPLETED',
    risk_level: 'HIGH',
    has_conflict: true,
    check_result: {
      decision: {
        status: 'WAIVED',
        coverageStatus: 'COMPLETE',
        coverageNotice: '已完成全所客户与案件检索。',
      },
      waiver: {
        id: 'waiver-approved',
        status: 'APPROVED',
        approved_conditions: ['建立信息隔离墙', '每月由合规负责人复核'],
        expiry_date: '2026-12-31T00:00:00.000Z',
      },
      riskAssessment: {
        overallRisk: 'HIGH',
        riskScore: 82,
        requiresApproval: true,
        primaryEvidence: {
          requestedParty: '云帆科技有限公司',
          ruleCode: 'CONFLICT-DIRECT-001',
          matchType: 'EXACT',
          sourceCaseNumber: 'CASE-2025-0088',
        },
      },
    },
  },
  CLEAR: {
    id: 'qa-clear',
    title: '无冲突立案测试案件',
    client_name: '清源咨询有限公司',
    status: 'COMPLETED',
    risk_level: 'LOW',
    has_conflict: false,
    check_result: {
      decision: { status: 'CLEAR', coverageStatus: 'COMPLETE' },
      conflictCases: [],
      riskAssessment: {
        overallRisk: 'LOW',
        riskScore: 0,
        requiresApproval: false,
        primaryEvidence: {
          requestedParty: '清源咨询有限公司',
          queryName: '清源咨询有限公司',
        },
      },
    },
  },
  BLOCKED: {
    id: 'qa-blocked',
    title: '历史案件标题不得作为命中主体',
    client_name: '当前申请客户',
    status: 'COMPLETED',
    risk_level: 'CRITICAL',
    has_conflict: true,
    check_result: {
      decision: { status: 'BLOCKED', coverageStatus: 'COMPLETE' },
      review: { id: 'review-confirmed-blocked', decision: 'confirmed_conflict', reviewerName: '独立复核人' },
      riskAssessment: { overallRisk: 'CRITICAL', riskScore: 96, requiresApproval: true },
    },
    conflict_cases: [{
      id: 'source-case',
      case_no: 'CASE-2024-0066',
      case_name: '受限历史案件',
      risk_level: 'CRITICAL',
      evidence: [{
        requestedParty: '真实主命中实体',
        ruleCode: 'CONFLICT-OPPOSING-001',
        matchType: 'EXACT_NORMALIZED',
        sourceCaseNumber: 'CASE-2024-0066',
        summary: '当前对方是本所既有客户。',
      }],
    }],
  },
  STALE: {
    id: 'qa-stale',
    title: '检测结果过期测试案件',
    client_name: '时效测试客户',
    status: 'STALE',
    risk_level: 'CRITICAL',
    has_conflict: true,
    check_result: {
      stale: true,
      decision: { status: 'BLOCKED' },
      riskAssessment: { overallRisk: 'CRITICAL', riskScore: 99, requiresApproval: true },
    },
  },
  COMPLETE_EVIDENCE: {
    id: 'CCT_373e_complete_evidence',
    title: '完整证据回填测试案件',
    client_name: '青海云岭建设有限公司',
    matched_type: 'EXACT',
    status: 'COMPLETED',
    risk_level: 'CRITICAL',
    has_conflict: true,
    search_parameters: {
      query: '青海云岭建设有限公司',
      searchDepth: 'STANDARD',
      searchYears: 0,
    },
    check_result: {
      decision: { status: 'BLOCKED' },
      riskAssessment: { overallRisk: 'CRITICAL', requiresApproval: true },
      conflictCases: [{
        id: 'historical-source-case',
        case_no: 'CASE-2025-0373',
        case_name: '上海示例科技常年法律顾问案',
        evidence: [{
          requestedParty: '上海示例科技有限公司',
          historicalClientName: '上海示例科技有限公司（客户主档）',
          ruleCode: 'DIRECT_ADVERSE_CURRENT_CLIENT',
          matchType: 'EXACT',
          subjectRole: 'CLIENT',
          sourceCaseNumber: 'CASE-2025-0373',
          riskScore: 94,
          summary: '当前被检索对方与本所现有客户主档完全一致。',
        }],
      }],
    },
  },
  PRINT_ESCAPED: {
    id: 'CCT_PRINT_ESCAPED',
    title: '打印报告 <案件>',
    client_name: '客户 & 归档组',
    matched_subject: '主体 <待核验>',
    evidence_summary: '<img src=x onerror=alert(1)> & 未转义内容',
    status: 'COMPLETED',
    risk_level: 'MEDIUM',
    has_conflict: true,
    check_result: {
      decision: { status: 'REVIEW_REQUIRED' },
      riskAssessment: { overallRisk: 'MEDIUM', riskScore: 54, requiresApproval: false },
    },
  },
  ASSIGNED_APPROVAL: {
    id: 'CCT_ASSIGNED_APPROVAL',
    approval_id: '880',
    approval_status: 'submitted',
    approval_request_number: 'APR-ASSIGNED-880',
    approval_current_approver_id: '5',
    title: '核查人待处理冲突审批',
    client_name: '星河智联科技有限公司',
    status: 'COMPLETED',
    risk_level: 'MEDIUM',
    has_conflict: true,
    check_result: {
      decision: { status: 'REVIEW_REQUIRED', coverageStatus: 'COMPLETE' },
      riskAssessment: { overallRisk: 'MEDIUM', requiresApproval: true },
    },
  },
}

async function openConflictScenario(page: Page, scenario: Scenario, user: 'lawyer' | 'conflictOfficer' = 'lawyer') {
  await seedAuthenticatedUser(page, user)
  const item = scenarioItems[scenario]
  await page.route('**/api/v1/dashboard/command-center**', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: {
          generated_at: '2026-07-13T08:00:00.000Z',
          summary: { active_cases: 1, pending_approvals: 0 },
          risk_queue: [item],
        },
      }),
    })
  })
  await page.goto(`/conflict?task_id=${item.id}`)
  await waitForPageLoad(page)
  await waitForAppShell(page)
  await expect(page.getByRole('dialog', { name: '冲突检测详情' })).toBeVisible()
}

async function fillCaseIntakeBasics(page: Page) {
  await page.getByRole('textbox', { name: '案件名称 *' }).fill('冲突门禁 E2E 案件')
  await selectIntakeOption(page.getByRole('combobox', { name: '案件类型 *' }), '商事诉讼')
  await selectIntakeOption(page.getByRole('combobox', { name: '业务领域 *' }), '公司与并购')
  await selectIntakeOption(page.getByRole('combobox', { name: '子领域 *' }), '投资与融资')
  await selectIntakeOption(page.getByRole('combobox', { name: '我方当事人（客户）' }), '上海示例科技有限公司')
  await page.getByPlaceholder('输入对方当事人名称').fill('冲突测试对方')
  await page.getByPlaceholder('输入证件号或统一社会信用代码').fill('91310000TESTCONFLICT01')
  await page.getByRole('textbox', { name: '案情摘要 *' }).fill('验证冲突结果对立案提交的前置门禁。')
  await selectIntakeOption(page.getByRole('combobox', { name: '负责律师预览' }), '张律师 · 争议解决部')
}

test.describe('冲突决策单一状态', () => {
  test('核查岗可以从冲突清单处理新主体登记', async ({ page }) => {
    await seedAuthenticatedUser(page, 'conflictOfficer')
    await page.goto('/conflict')
    await waitForPageLoad(page)
    await waitForAppShell(page)

    await expect(page.getByRole('heading', { name: '新主体登记待确认（1）' })).toBeVisible()
    await expect(page.getByText('虚构启明精密制造有限公司')).toBeVisible()
    await page.getByRole('button', { name: '核验主体身份' }).click()
    const dialog = page.getByRole('dialog', { name: '核验新主体登记' })
    await expect(dialog.getByText(/不得只凭名称判断/)).toBeVisible()
    await dialog.getByLabel('核验或驳回依据 *').fill('已核验营业执照原件和统一社会信用代码，确认建立新主体档案。')
    await dialog.getByRole('button', { name: '确认处理结果' }).click()
    await expect(page.locator('.ant-message')).toContainText('主体身份已确认')
  })

  test('WAIVED 只允许按批准条件继续，不出现审批或再次豁免', async ({ page }) => {
    await openConflictScenario(page, 'WAIVED')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const decisionCard = dialog.locator('section.ng-panel', { hasText: '接案决策' })

    await expect(decisionCard.getByText('按批准条件继续', { exact: true })).toBeVisible()
    await expect(dialog.getByText(/建立信息隔离墙.*每月由合规负责人复核/)).toBeVisible()
    const expiry = dialog.locator('article', { hasText: '有效期限' })
    await expect(expiry).toContainText(/2026|2027/)
    await expect(expiry).not.toContainText('未设置')
    await expect(dialog.getByRole('button', { name: '申请豁免评估' })).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: '发起冲突审批' })).toHaveCount(0)
  })

  test('CLEAR/LOW/零命中明确可提交立案审批且无冲突处置入口', async ({ page }) => {
    await openConflictScenario(page, 'CLEAR')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const decisionCard = dialog.locator('section.ng-panel', { hasText: '接案决策' })

    await expect(decisionCard.getByText('可提交立案审批', { exact: true })).toBeVisible()
    await expect(dialog.getByText(/不得提交/)).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: '申请豁免评估' })).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: '发起冲突审批' })).toHaveCount(0)
  })

  test('人工 confirmed_conflict 终态不重复发起复核且只保留一个豁免入口', async ({ page }) => {
    await openConflictScenario(page, 'BLOCKED')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const decisionCard = dialog.locator('section.ng-panel', { hasText: '接案决策' })

    await expect(decisionCard.getByText('已暂停接案', { exact: true })).toBeVisible()
    await expect(
      dialog
        .locator('article', { hasText: '命中历史主体' })
        .getByText('真实主命中实体', { exact: true }),
    ).toBeVisible()
    await expect(dialog.getByText('历史案件标题不得作为命中主体', { exact: true })).toHaveCount(1)
    const waiverAction = dialog.getByRole('button', { name: '申请豁免评估' })
    await expect(waiverAction).toHaveCount(1)
    await expect(waiverAction).toBeEnabled()
    await expect(dialog.getByRole('button', { name: '发起冲突审批' })).toHaveCount(0)
  })

  test('STALE 隐藏旧严重处置，只显示结果过期', async ({ page }) => {
    await openConflictScenario(page, 'STALE')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const decisionCard = dialog.locator('section.ng-panel', { hasText: '接案决策' })

    await expect(decisionCard.getByText('冲突检测结果已过期', { exact: true })).toBeVisible()
    await expect(dialog.getByText('已暂停接案', { exact: true })).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: '申请豁免评估' })).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: '发起冲突审批' })).toHaveCount(0)
  })

  test('完整 evidence 回填风险汇总且区分冲突类型与匹配方式', async ({ page }) => {
    await openConflictScenario(page, 'COMPLETE_EVIDENCE')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const conflictType = dialog.locator('article', { hasText: '主冲突类型' })
    await expect(conflictType).toContainText('当前对方为本所现有客户')
    await expect(conflictType).not.toContainText('EXACT')

    const riskSummary = dialog.locator('section.ng-panel').filter({ hasText: '风险评估结果' })
    const row = (label: string) => riskSummary.locator('tr', { hasText: label })
    await expect(row('风险评分')).toContainText('暂不评分')
    await expect(row('检索主体')).toContainText('上海示例科技有限公司')
    await expect(row('检索主体')).not.toContainText('青海云岭建设有限公司')
    await expect(row('匹配主体')).toContainText('上海示例科技有限公司（客户主档）')
    await expect(row('匹配方式')).toContainText('规范化名称完全一致')
    await expect(row('比对方法')).toContainText('规范化名称比对')
    await expect(row('主体角色')).toContainText('客户/委托人')
    await expect(row('规则编号')).toContainText('对方为本所现有客户')
    await expect(row('来源案件')).toContainText('受限历史事项')
    await expect(row('来源案件')).not.toContainText('CASE-2025-0373')
    for (const label of ['风险评分', '匹配方式', '比对方法', '主体角色', '规则编号', '来源案件']) {
      await expect(row(label)).not.toContainText('未提供')
    }

    await dialog.locator('.ant-modal-footer button').first().click()
    await expect(dialog).toBeHidden()
    const listRow = page.locator('.conflict-list-table tbody tr').filter({ hasText: '完整证据回填测试案件' })
    await expect(listRow.locator('td').nth(3)).toHaveText('规范化名称完全一致')
    await expect(listRow.locator('td').nth(7)).toContainText('当前被检索对方与本所现有客户主档完全一致。')
  })

  test('范围受限记录明确归入待人工复核，不显示为可忽略提示', async ({ page }) => {
    await openConflictScenario(page, 'PRINT_ESCAPED')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    await dialog.locator('.ant-modal-footer button').first().click()
    await expect(dialog).toBeHidden()

    const overview = page.locator('.batch-info-grid.compact').filter({ hasText: '待人工复核' })
    await expect(overview.locator('p').filter({ hasText: '待人工复核' })).toContainText('1 条')
    await expect(page.getByText(/当前账号可见的冲突任务：存在 1 条待人工复核记录/)).toBeVisible()
    const complianceWarning = page
      .locator('.batch-conflict-side p')
      .filter({ hasText: '未发现高风险' })
    await expect(complianceWarning).toBeVisible()
    await expect(complianceWarning).toContainText('待人工复核记录')
    await expect(complianceWarning).toContainText('不得继续接案')

    await page.getByRole('button', { name: '筛选待人工复核' }).click()
    await expect(
      page.locator('.conflict-list-table tbody tr').filter({ hasText: '打印报告 <案件>' }),
    ).toHaveCount(1)
  })

  test('普通律师可为机器自动 BLOCKED 发起首次复核并进入后端复用的审批', async ({ page }) => {
    let approvalRequests = 0
    await openConflictScenario(page, 'COMPLETE_EVIDENCE')
    await page.route('**/api/v1/conflict/tasks/CCT_373e_complete_evidence/approval', async (route) => {
      approvalRequests += 1
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ success: true, data: { approval_id: 770, request_number: 'AP-EXISTING-770', reused: true } }),
      })
    })
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const decisionCard = dialog.locator('section.ng-panel', { hasText: '接案决策' })
    await expect(decisionCard.getByText('机器检测已自动阻断，等待独立复核', { exact: true })).toBeVisible()
    await expect(dialog.getByRole('button', { name: '申请豁免评估' })).toHaveCount(0)
    const reviewAction = dialog.getByRole('button', { name: '发起冲突审批' })
    await expect(reviewAction).toHaveCount(1)
    await reviewAction.click()

    await expect(page.locator('.ant-message')).toContainText('已进入现有冲突审批：AP-EXISTING-770')
    await expect(page).toHaveURL(/\/approval\/770$/)
    expect(approvalRequests).toBe(1)
  })

  test('首次创建冲突审批显示新建提示并保持审批导航', async ({ page }) => {
    await openConflictScenario(page, 'COMPLETE_EVIDENCE')
    await page.route('**/api/v1/conflict/tasks/CCT_373e_complete_evidence/approval', async (route) => {
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ success: true, data: { approval_id: 771, request_number: 'AP-NEW-771', reused: false } }),
      })
    })
    await page.getByRole('dialog', { name: '冲突检测详情' }).getByRole('button', { name: '发起冲突审批' }).click()
    await expect(page.locator('.ant-message')).toContainText('已创建冲突审批：AP-NEW-771')
    await expect(page).toHaveURL(/\/approval\/771$/)
  })

  test('打印检测报告包含归档字段并转义动态文本', async ({ page }) => {
    await openConflictScenario(page, 'PRINT_ESCAPED')
    await page.evaluate(() => {
      ;(window as any).__printReportHtml = ''
      ;(window as any).__printCalled = false
      ;(window as any).open = () => {
        const reportWindow = {
          document: {
            open: () => undefined,
            write: (html: string) => { ;(window as any).__printReportHtml = html },
            close: () => undefined,
          },
          focus: () => undefined,
          print: () => { ;(window as any).__printCalled = true },
        }
        return reportWindow
      }
    })
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    await dialog.locator('.ant-modal-footer button').first().click()
    await expect(dialog).toBeHidden()
    await page.getByRole('button', { name: '打印/导出 PDF' }).click()

    const reportHtml = await page.evaluate(() => (window as any).__printReportHtml as string)
    expect(reportHtml).toContain('利益冲突检测报告')
    expect(reportHtml).toContain('生成时间')
    expect(reportHtml).toContain('检测范围')
    expect(reportHtml).toContain('总数')
    expect(reportHtml).toContain('打印报告 &lt;案件&gt;')
    expect(reportHtml).toContain('&lt;img src=x onerror=alert(1)&gt; &amp; 未转义内容')
    expect(reportHtml).not.toContain('<img src=x onerror=alert(1)>')
    expect(await page.evaluate(() => Boolean((window as any).__printCalled))).toBe(true)
  })

  test('打印窗口被浏览器拦截时显示明确反馈', async ({ page }) => {
    await openConflictScenario(page, 'PRINT_ESCAPED')
    await page.evaluate(() => {
      ;(window as any).open = () => null
    })
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    await dialog.locator('.ant-modal-footer button').first().click()
    await expect(dialog).toBeHidden()
    await page.getByRole('button', { name: '打印/导出 PDF' }).click()
    await expect(page.locator('.ant-message')).toContainText('无法打开打印窗口，请允许浏览器弹出窗口后重试')
  })

  test('CLEAR/LOW/零命中在清单和打印报告中不把客户显示为命中主体', async ({ page }) => {
    await openConflictScenario(page, 'CLEAR')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    await dialog.locator('.ant-modal-footer button').first().click()
    await expect(dialog).toBeHidden()

    const row = page.locator('.conflict-list-table tbody tr').filter({ hasText: '无冲突立案测试案件' })
    await expect(row.locator('td').nth(2)).toHaveText('无命中主体')
    await expect(row.locator('td').nth(2)).not.toContainText('清源咨询有限公司')
    await expect(row.locator('td').nth(3)).toHaveText('无命中')
    await expect(row.locator('td').nth(7)).toHaveText('未发现可识别冲突')

    await page.evaluate(() => {
      ;(window as any).__printReportHtml = ''
      ;(window as any).open = () => ({
        document: {
          open: () => undefined,
          write: (html: string) => { ;(window as any).__printReportHtml = html },
          close: () => undefined,
        },
        focus: () => undefined,
        print: () => undefined,
      })
    })
    await page.getByRole('button', { name: '打印/导出 PDF' }).click()
    const reportHtml = await page.evaluate(() => (window as any).__printReportHtml as string)
    expect(reportHtml).toContain('<td>无冲突立案测试案件</td>')
    expect(reportHtml).toContain('<td>清源咨询有限公司</td>\n        <td>无命中主体</td>')
    expect(reportHtml).toContain('<td>未发现可识别冲突</td>')
    expect(reportHtml).not.toContain('<td>清源咨询有限公司</td>\n        <td>清源咨询有限公司</td>')
  })

  test('具有复核权限的角色对机器 BLOCKED 显示页面内人工复核区', async ({ page }) => {
    await openConflictScenario(page, 'COMPLETE_EVIDENCE', 'conflictOfficer')
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    await expect(dialog.getByRole('heading', { name: '人工复核记录' })).toBeVisible()
    await expect(dialog.getByRole('button', { name: '提交人工复核结论' })).toBeVisible()
    await expect(dialog.getByRole('button', { name: '发起冲突审批' })).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: '申请豁免评估' })).toHaveCount(0)
  })

  test('当前核查人从冲突详情直接进入已分配审批，不重复创建审批', async ({ page }) => {
    let createApprovalRequests = 0
    await openConflictScenario(page, 'ASSIGNED_APPROVAL', 'conflictOfficer')
    page.on('request', (request) => {
      if (request.url().includes('/conflict/tasks/CCT_ASSIGNED_APPROVAL/approval')) {
        createApprovalRequests += 1
      }
    })

    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    const action = dialog.getByRole('button', { name: '处理冲突审批' })
    await expect(action).toBeVisible()
    await action.click()

    await expect(page).toHaveURL(/\/approval\/880$/)
    expect(createApprovalRequests).toBe(0)
  })

  test('技术管理员不能代替专业冲突复核人查看冲突详情', async ({ page }) => {
    await seedAuthenticatedUser(page, 'admin')
    await page.goto('/conflict?task_id=CCT_373e_complete_evidence')
    await waitForPageLoad(page)
    await waitForAppShell(page)

    await expect(page.getByText('无权访问', { exact: true })).toBeVisible()
    await expect(page.getByRole('dialog', { name: '冲突检测详情' })).toHaveCount(0)
  })

  test('直接访问不可见冲突任务时应给出不泄密提示', async ({ page }) => {
    await seedAuthenticatedUser(page, 'lawyer')
    await page.goto('/conflict?task_id=NOT-VISIBLE-TO-CURRENT-LAWYER')
    await waitForPageLoad(page)

    await expect(page.getByRole('heading', { name: '指定冲突任务不可访问' })).toBeVisible()
    await expect(page.getByText('未找到该任务，或当前账号无权查看。')).toBeVisible()
  })
})

test.describe('立案冲突门禁', () => {
  test.beforeEach(async ({ page }) => {
    await seedAuthenticatedUser(page, 'lawyer')
  })

  test('BLOCKED 检测完成后提交按钮预先禁用并显示原因', async ({ page }) => {
    await page.route('**/api/v1/case-intakes/801/conflict-check', async (route) => {
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          data: {
            taskId: 'CHK-2026-ASYNC-001', status: 'COMPLETED', revision: 'rev-801-3', result: {
              checkId: 'CHK-2026-ASYNC-001',
              record: { id: 'CHK-2026-ASYNC-001' },
              hasConflict: true,
              decision: { status: 'BLOCKED' },
              riskAssessment: { overallRisk: 'CRITICAL', riskScore: 98, requiresApproval: true },
            },
          },
        }),
      })
    })
    await page.goto('/case/create')
    await fillCaseIntakeBasics(page)
    await page.getByRole('button', { name: '保存并进行利益冲突检查' }).click()
    await expect(page.locator('.ant-message')).toContainText('利益冲突检查已完成')

    const submit = page.getByRole('button', { name: '提交审批并等待成案' })
    await expect(submit).toBeDisabled()
    await submit.locator('..').hover()
    await expect(page.getByRole('tooltip')).toContainText('精确命中已禁止立案')
    await expect(page.getByRole('button', { name: '进入本案冲突复核' })).toHaveCount(1)
  })

  test('STALE 在步骤区和底栏统一过期，并可保存最新输入重新检测', async ({ page }) => {
    let conflictCheckRequests = 0
    let intakeUpdateRequests = 0
    let latestIntakeUpdateBody = ''
    page.on('request', (request) => {
      if (new URL(request.url()).pathname === '/api/v1/case-intakes/801/conflict-check' && request.method() === 'POST') conflictCheckRequests += 1
      if (new URL(request.url()).pathname === '/api/v1/case-intakes/801' && request.method() === 'PUT') {
        intakeUpdateRequests += 1
        latestIntakeUpdateBody = request.postData() || ''
      }
    })
    await page.goto('/case/create')
    await fillCaseIntakeBasics(page)
    await page.getByRole('button', { name: '保存并进行利益冲突检查' }).click()
    await expect(page.locator('.ant-message')).toContainText('利益冲突检查已完成')

    await page.getByRole('button', { name: '返回基本信息' }).click()
    await page.getByPlaceholder('输入对方当事人名称').fill('变更后的冲突测试对方')
    await page.locator('.batch-stepper').getByRole('button', { name: /利益冲突检查/ }).click()
    await expect(page.getByText('结果已过期', { exact: true })).toHaveCount(3)
    await expect(page.getByRole('button', { name: '提交审批并等待成案' })).toBeDisabled()
    await expect(page.getByRole('button', { name: '进入本案冲突复核' })).toHaveCount(0)

    await page.getByRole('button', { name: '保存最新输入并检测', exact: true }).click()
    await expect.poll(() => intakeUpdateRequests).toBe(1)
    expect(latestIntakeUpdateBody).toContain('变更后的冲突测试对方')
    await expect.poll(() => conflictCheckRequests).toBe(2)
    await expect(page.getByText('结果已过期', { exact: true })).toHaveCount(0)
  })
})

test.describe('冲突审批快照兼容', () => {
  test('优先展示新快照顶层客户、对方和主要来源证据', async ({ page }) => {
    await seedAuthenticatedUser(page, 'lawyer')
    await page.route('**/api/v1/approvals/702', async (route) => {
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          data: {
            id: 702,
            request_number: 'AP-CONFLICT-702',
            title: '新形状冲突审批快照',
            type: 'conflict_approval',
            status: 'pending',
            applicant_name: '张律师',
            metadata: {
              client: { name: '旧版客户不应展示' },
              parties: [{ role: 'opposing_party', name: '旧版对方不应展示' }],
            },
          },
        }),
      })
    })
    await page.route('**/api/v1/approvals/702/snapshot', async (route) => {
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          data: {
            snapshot: {
              client_name: '新快照真实客户有限公司',
              case_creation_config: { case_type: 'civil', case_name: '新快照民事争议' },
              opposing_parties: [{ name: '新快照真实对方集团' }],
              subjects: [{ role: 'opposing_party', name: '新快照真实对方集团' }],
              normalizedSubjects: [{ role: 'opposing_party', originalName: '新快照真实对方集团', normalizedName: '新快照真实对方集团有限公司' }],
              decision: { status: 'REVIEW_REQUIRED', primarySubject: '决策层候选主体' },
              evidence: [{
                requestedParty: '结构化主要命中主体',
                sourceCaseNumber: 'CASE-SOURCE-2026-009',
                ruleCode: 'CONFLICT-CLIENT-EXACT-001',
                summary: '该对方是本所现有客户。',
              }],
              metadata: {
                client_name: 'metadata 客户不应覆盖顶层',
                opposing_parties: [{ name: 'metadata 对方不应覆盖顶层' }],
                subjects: [{ name: 'metadata 主体不应覆盖顶层' }],
                normalizedSubjects: [{ normalizedName: 'metadata 规范名不应覆盖顶层' }],
                decision: { status: 'BLOCKED' },
                evidence: [{ requestedParty: 'metadata 证据不应覆盖顶层' }],
              },
            },
          },
        }),
      })
    })
    await page.route('**/api/v1/integration/approvals/702/status', async (route) => {
      await route.fulfill({ contentType: 'application/json', body: JSON.stringify({ success: true, data: { status: 'pending' } }) })
    })

    await page.goto('/approval/702')
    await waitForPageLoad(page)
    await waitForAppShell(page)
    await expect(page.getByRole('heading', { name: '新形状冲突审批快照' })).toBeVisible()

    const applicationInfo = page.locator('section.ng-panel', { has: page.getByRole('heading', { name: '申请信息' }) })
    const clientRow = applicationInfo.locator('p').filter({ hasText: '关联客户' })
    const opposingPartyRow = applicationInfo.locator('p').filter({ hasText: '对方当事人' })
    await expect(clientRow).toBeVisible()
    await expect(clientRow).toContainText('新快照真实客户有限公司')
    await expect(opposingPartyRow).toBeVisible()
    await expect(opposingPartyRow).toContainText('新快照真实对方集团')
    await expect(applicationInfo.locator('p').filter({ hasText: '案件类型' })).toContainText('民事')
    const conflictSummary = page.locator('section.ng-panel', { has: page.getByRole('heading', { name: '冲突检测摘要' }) })
    await expect(page.getByText('总体风险等级：待人工复核')).toBeVisible()
    await expect(page.getByText(/不能作为无冲突结论/)).toBeVisible()
    const primarySubjectRow = conflictSummary.locator('p').filter({ hasText: '结构化主要命中主体' })
    const evidenceRow = conflictSummary.locator('p').filter({ hasText: 'CASE-SOURCE-2026-009' })
    await expect(primarySubjectRow).toBeVisible()
    await expect(evidenceRow).toBeVisible()
    await expect(evidenceRow).toContainText(/CASE-SOURCE-2026-009.*其他规则.*该对方是本所现有客户/)
    await expect(page.getByText('来自审批快照', { exact: true })).toHaveCount(0)
    await expect(page.getByText(/不应展示|不应覆盖顶层/)).toHaveCount(0)
  })
})

test('指定核查人原生保存信息不足意见，失败可重试，重开只读回本张意见', async ({ page }) => {
  await seedAuthenticatedUser(page, 'conflictOfficer')
  const id = 'CCT_CURRENT'
  const notes = '已核对当前主体，历史合伙档案尚待补充。'
  let review: Record<string, unknown> | null = null
  let rejectOnce = true
  let reviewerId = 6
  const posts: unknown[] = []
  await page.route('**/api/v1/conflict/tasks/CCT_CURRENT/*', route => {
    const path = new URL(route.request().url()).pathname
    const ok = (data: unknown) => route.fulfill({ json: { success: true, data } })
    if (path.endsWith('/result')) return ok({
      task: { taskId: id, checkId: id, intakeId: '801', status: 'COMPLETED' },
      result: { checkId: id, decision: { status: 'REVIEW_REQUIRED', coverageStatus: 'COVERAGE_LIMITED',
        coverageNotice: '历史合伙档案尚未登记', recommendation: '核准档案范围' } },
    })
    if (path.endsWith('/reviewer-assignment')) return ok({ id: 1, check_id: id, reviewer_id: reviewerId, status: 'ACTIVE' })
    if (path.endsWith('/review') && route.request().method() === 'GET') return ok(review)
    if (path.endsWith('/review') && route.request().method() === 'POST') {
      const body = route.request().postDataJSON()
      posts.push(body)
      if (rejectOnce) {
        rejectOnce = false
        return route.fulfill({ status: 409, json: { success: false, message: '保存被拒绝' } })
      }
      review = { ...body, id: 7, checkId: id, reviewerName: '指定核查人', createdAt: '2026-12-05T09:00:00Z' }
      return ok(review)
    }
    return route.abort()
  })
  await page.goto('/conflict?focus=review&intake_id=801&task_id=' + id)
  const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
  const submit = dialog.getByRole('button', { name: '提交人工复核结论' })
  const opinion = dialog.getByPlaceholder('填写核对对象、数据来源和判断依据')
  await expect(dialog.getByText('不能代其提交本次复核结论', { exact: false })).toBeVisible()
  await expect(submit).toBeDisabled()
  reviewerId = 5
  await page.reload()
  await expect(opinion).toBeEnabled()
  await dialog.getByRole('combobox', { name: '选择复核结论' }).click()
  await expect(page.getByRole('option', { name: '无冲突', exact: true })).toHaveCount(0)
  await page.locator('.ant-select-item-option').filter({ hasText: '信息不足' }).click()
  await opinion.fill(notes)
  await submit.click()
  await expect(page.locator('.ant-message')).toContainText('保存被拒绝')
  await expect(opinion).toHaveValue(notes)
  await submit.click()
  await expect(dialog.getByText(notes, { exact: true })).toBeVisible()
  await page.reload()
  await expect(dialog.getByText(notes, { exact: true })).toBeVisible()
  await expect(dialog.getByText('指定核查人', { exact: true })).toBeVisible()
  await expect(dialog.getByRole('button', { name: '已完成复核' })).toBeDisabled()
  expect(posts).toEqual(Array(2).fill({ decision: 'insufficient_information', notes }))
})

})

test('独审：关闭单案详情后地址和所选任务是否保持一致', async ({ page }) => {
  await seedAuthenticatedUser(page, 'lawyer')
  const b = scenarioItems.CLEAR
  const a = 'CCT_SYNTHETIC_A'
  let queueReads = 0
  await page.route('**/api/v1/dashboard/command-center**', route => {
    queueReads++
    return route.fulfill({ json: { success: true, data: { summary: {}, risk_queue: [b] } } })
  })
  await page.route('**/api/v1/conflict/tasks/*/result', route => route.fulfill({ json: { success: true, data: {
    task: { taskId: a, checkId: a, intakeId: 'I-A', status: 'COMPLETED' },
    result: { checkId: a, hasConflict: false, decision: { status: 'REVIEW_REQUIRED', coverageStatus: 'COVERAGE_LIMITED' } },
  } } }))
  await page.route('**/api/v1/conflict/tasks/*/review', route => route.fulfill({ json: { success: true, data: null } }))
  await page.goto('/conflict?focus=review&task_id=' + a + '&intake_id=I-A')
  const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
  await expect(dialog.getByText('本次检测编号：' + a)).toBeVisible()
  await dialog.locator('.ant-modal-close').click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('row').filter({ hasText: b.title })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '查看详情' })).toHaveCount(0)
  await page.getByRole('button', { name: '打开本次复核' }).click()
  await expect(dialog.getByText('本次检测编号：' + a)).toBeVisible()
  await dialog.getByRole('button', { name: /^关\s*闭$/ }).click()
  expect(queueReads).toBe(0)
  await page.getByRole('button', { name: '返回冲突清单' }).click()
  await expect(page).toHaveURL(url => url.pathname === '/conflict' && !url.search)
  await expect(page.getByRole('row').filter({ hasText: b.title })).toBeVisible()
})
for (const [status, currentTitle] of [['UNDER_REVIEW', '等待独立复核'], ['APPROVED', '按批准条件继续']]) {
  test('正式案件工作台读取独立豁免 ' + status + '，历史回执保留原机检建议', async ({ page }) => {
    await seedAuthenticatedUser(page, 'conflictOfficer')
    const item = { ...scenarioItems.BLOCKED, case_id: '801', id: 'CCT_CASE_801' }
    const reads: string[] = []
    await page.route('**/api/v1/dashboard/command-center**', route => route.fulfill({
      json: { success: true, data: { risk_queue: [item, scenarioItems.CLEAR] } },
    }))
    await page.route('**/api/v1/conflict/tasks/*/waiver', route => {
      reads.push(new URL(route.request().url()).pathname)
      return route.fulfill({ json: { success: true, data: {
        id: 'w-801', conflict_check_id: item.id, case_id: item.case_id, status, approved_conditions: ['隔离相关材料'],
      } } })
    })
    await page.route('**/api/v1/conflict/tasks/*/result', route => {
      reads.push(new URL(route.request().url()).pathname)
      return route.fulfill({ json: { success: true, data: {
        task: { taskId: item.id, checkId: item.id, subjectCaseId: item.case_id, status: 'COMPLETED' },
        result: { checkId: item.id, decision: { status: 'BLOCKED', recommendation: '原机检建议暂停接案并核实主体' } },
      } } })
    })
    await page.goto('/conflict')
    const row = page.getByRole('row').filter({ hasText: item.title })
    await expect(row).toBeVisible()
    expect(reads).toEqual([])
    await row.getByRole('button', { name: '查看详情' }).click()
    const dialog = page.getByRole('dialog', { name: '冲突检测详情' })
    await expect(dialog.locator('section.ng-panel', { hasText: '接案决策' })).toContainText(currentTitle)
    await expect(dialog.getByRole('button', { name: '申请豁免评估' })).toHaveCount(0)
    await dialog.getByRole('button', { name: '查看机检历史回执' }).click()
    const receipt = dialog.getByRole('region', { name: '机检历史回执' })
    await expect(receipt).toContainText('BLOCKED')
    await expect(receipt).toContainText('原机检建议暂停接案并核实主体')
    expect(reads).toEqual(['waiver', 'result'].map(part => '/api/v1/conflict/tasks/' + item.id + '/' + part))
  })
}

for (const held of ['result','review']) {
  test('独审：切换单案后 A 的 '+held+' 晚到仍保留 B', async ({page}) => {
    await seedAuthenticatedUser(page, 'lawyer')
    await page.addInitScript(({held}) => {
      const w = window as any
      const fetchNormally = window.fetch.bind(window)
      window.fetch = async (input, init) => {
        const url = new URL(input instanceof Request ? input.url : String(input),location.origin)
        const parts = url.pathname.match(/^\/api\/v1\/conflict\/tasks\/(QA-[AB])\/(result|review)$/)
        if (!parts) return fetchNormally(input,init)
        const [, id, kind] = parts
        if (id==='QA-A' && kind===held) await new Promise<void>(resolve => {w.releaseReviewFixture=resolve})
        const intakeId = id==='QA-A' ? '801' : '802'
        const data = kind==='result' ? {
          task:{taskId:id,checkId:id,intakeId,status:'COMPLETED'},
          result:{checkId:id,decision:{status:'REVIEW_REQUIRED',coverageStatus:'COVERAGE_LIMITED'}},
        } : {id:1,checkId:id,decision:'insufficient_information',reviewerName:'合成核查人',notes:'合成意见 '+id,createdAt:'2026-12-05T09:00:00Z'}
        return new Response(JSON.stringify({success:true,data}),{headers:{'Content-Type':'application/json'}})
      }
    },{held})
    await page.goto('/conflict?focus=review&intake_id=801&task_id=QA-A')
    await page.waitForFunction(() => typeof (window as any).releaseReviewFixture==='function')
    await page.evaluate(() => {
      history.pushState(null,'','/conflict?focus=review&intake_id=802&task_id=QA-B')
      dispatchEvent(new PopStateEvent('popstate'))
    })
    const dialog=page.getByRole('dialog',{name:'冲突检测详情'})
    await expect(dialog.getByText('合成意见 QA-B',{exact:true})).toBeVisible()
    await page.evaluate(async () => {
      ;(window as any).releaseReviewFixture()
      await new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve())))
    })
    await expect(page).toHaveURL(url=>url.searchParams.get('task_id')==='QA-B')
    await expect(dialog.getByText('本次检测编号：QA-B')).toBeVisible()
    await expect(dialog.getByText('合成意见 QA-B',{exact:true})).toBeVisible()
    await expect(page.getByText(/合成意见 QA-A|本次检测编号：QA-A/)).toHaveCount(0)
  })
}
