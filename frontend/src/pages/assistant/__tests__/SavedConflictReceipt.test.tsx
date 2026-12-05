import { expect, jest, test } from '@jest/globals'
import '@testing-library/jest-dom/jest-globals'
import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import SavedConflictReceipt from '../SavedConflictReceipt'

type RequestReceipt = (path: string) => Promise<unknown>

const intakeId = 'INT-1'
const taskId = 'CCT_1'
const props = { intakeId, taskId }
const task = { intakeId, taskId, checkId: taskId, status: 'COMPLETED', hasConflict: false, riskLevel: 'LOW' }
// apiRequest 已解包 data。律师投影保留 coverageStatus，把历史机器结论改为 REVIEW_REQUIRED。
const decision = {
  status: 'REVIEW_REQUIRED', coverageStatus: 'COVERAGE_LIMITED', requiresManualReview: true,
  ruleCodes: null, restrictedCount: 1, evidenceCount: 0, recommendation: '存在受隔离记录，请联系独立冲突核查人',
}
const result = {
  checkId: taskId, hasConflict: false, decision,
  conflictCases: [{ restricted: true, description: '受限历史事项' }],
  riskAssessment: { overallRisk: 'REVIEW_REQUIRED' },
}
const receipt = { task, result }
const button = () => screen.getByRole('button')

test('键盘按需读取律师回执，只显示历史决策、覆盖范围和人工核实提示', async () => {
  const apiRequest = jest.fn<RequestReceipt>().mockResolvedValue(receipt)
  const user = userEvent.setup()
  render(<SavedConflictReceipt {...props} apiRequest={apiRequest} />)
  expect(apiRequest).not.toHaveBeenCalled()
  expect(button()).toHaveAccessibleName('查看上次检测回执')
  expect(button()).toHaveAttribute('id', 'intake-coach-saved-receipt')
  await user.tab()
  expect(button()).toHaveFocus()
  await user.keyboard('{Enter}')
  expect(await screen.findByText('历史决策：待独立人工复核')).toBeVisible()
  expect(screen.getByRole('status')).toHaveTextContent('覆盖受限')
  expect(screen.getByRole('status')).toHaveTextContent('请由独立冲突核查人核实主体身份和档案范围')
  expect(screen.queryByText(/受限历史事项|可以审批/)).not.toBeInTheDocument()
  expect(apiRequest.mock.calls).toEqual([['/conflict/tasks/CCT_1/result']])
})

test.each([
  ['CLEAR', '上次检测未发现可识别冲突'],
  ['BLOCKED', '上次检测提示暂停接案'],
])('历史机器决策 %s 仅按原回执展示', async (status, label) => {
  const apiRequest = jest.fn<RequestReceipt>().mockResolvedValue({
    task, result: { ...result, decision: { status, coverageStatus: 'COMPLETE' } },
  })
  render(<SavedConflictReceipt {...props} apiRequest={apiRequest} />)
  fireEvent.click(button())
  expect(await screen.findByText('历史决策：' + label)).toBeVisible()
  expect(screen.getByRole('status')).toHaveTextContent('当时已登记的数据源覆盖完整')
  expect(screen.getByRole('status')).toHaveTextContent('如主体资料已变更，请按最新资料重新检测')
  expect(screen.queryByText(/可以审批/)).not.toBeInTheDocument()
})

test.each([['COVERAGE_LIMITED', false], ['COMPLETE', true]])('覆盖受限或要求人工核查时不显示无冲突', async (coverageStatus, requiresManualReview) => {
  const data = { task, result: { ...result, decision: { status: 'CLEAR', coverageStatus, requiresManualReview } } }
  render(<SavedConflictReceipt {...props} apiRequest={async () => data} />)
  fireEvent.click(button())
  expect(await screen.findByText('历史决策：待独立人工复核')).toBeVisible()
})

test.each([
  ['任务编号不符', { task: { ...task, taskId: 'other' }, result }],
  ['任务检测编号不符', { task: { ...task, checkId: 'other' }, result }],
  ['草稿不符', { task: { ...task, intakeId: 'other' }, result }],
  ['任务未完成', { task: { ...task, status: 'RUNNING' }, result }],
  ['失败任务', { task: { ...task, status: 'FAILED' }, result: { error: '内部错误' } }],
  ['任务状态未知', { task: { ...task, status: 'UNKNOWN' }, result }],
  ['结果编号不符', { task, result: { ...result, checkId: 'other' } }],
  ['结果缺失', { task }],
  ['扁平任务', { ...task, result }],
  ['决策缺失', { task, result: { ...result, decision: null } }],
  ['决策未知', { task, result: { ...result, decision: { ...decision, status: 'UNKNOWN' } } }],
  ['覆盖未知', { task, result: { ...result, decision: { ...decision, coverageStatus: 'UNKNOWN' } } }],
])('%s 时拒绝展示历史结论', async (_, response) => {
  render(<SavedConflictReceipt {...props} apiRequest={jest.fn<RequestReceipt>().mockResolvedValue(response)} />)
  fireEvent.click(button())
  expect(await screen.findByRole('button', { name: /重试/ })).toBeEnabled()
  expect(screen.queryByText(/历史决策：|历史覆盖情况：/)).not.toBeInTheDocument()
})

test('读取失败后可用同一个原生按钮重试', async () => {
  const apiRequest = jest.fn<RequestReceipt>().mockRejectedValueOnce(new Error('内部错误')).mockResolvedValueOnce(receipt)
  render(<SavedConflictReceipt {...props} apiRequest={apiRequest} />)
  const trigger = button()
  fireEvent.click(trigger)
  expect(await screen.findByRole('button', { name: /重试/ })).toBe(trigger)
  expect(screen.queryByText(/内部错误/)).not.toBeInTheDocument()
  trigger.focus()
  await userEvent.setup().keyboard(' ')
  expect(await screen.findByText(/历史决策：/)).toBeVisible()
  expect(apiRequest).toHaveBeenCalledTimes(2)
})

test('上次回执与所选编号不符时不能确认复查，重新核验成功才提供确认', async () => {
  const apiRequest = jest.fn<RequestReceipt>()
    .mockResolvedValueOnce({ task, result: { ...result, checkId: 'other' } })
    .mockResolvedValueOnce(receipt)
  render(<SavedConflictReceipt {...props} apiRequest={apiRequest} autoOpen>
    <button>确认并再次查利冲</button>
  </SavedConflictReceipt>)
  const retry = await screen.findByRole('button', { name: /重试/ })
  expect(screen.queryByRole('button', { name: '确认并再次查利冲' })).toBeNull()
  fireEvent.click(retry)
  expect(await screen.findByRole('button', { name: '确认并再次查利冲' })).toBeVisible()
  expect(apiRequest.mock.calls).toEqual([['/conflict/tasks/CCT_1/result'], ['/conflict/tasks/CCT_1/result']])
})

test.each([
  ['换草稿后晚到成功', { ...props, intakeId: 'INT-2' }, false],
  ['换任务后晚到失败', { ...props, taskId: 'CCT_2' }, true],
])('%s 不覆盖重新打开的回执', async (_, next, rejectLate) => {
  let finish!: () => void
  const late = new Promise((resolve, reject) => {
    finish = () => rejectLate ? reject(new Error()) : resolve(receipt)
  })
  const apiRequest = jest.fn<RequestReceipt>().mockReturnValueOnce(late).mockResolvedValueOnce({
    task, result: { ...result, decision: { ...decision, coverageStatus: 'COMPLETE' } },
  })
  const page = (ids: typeof props) => <SavedConflictReceipt {...ids} apiRequest={apiRequest} />
  const { rerender } = render(page(props))
  fireEvent.click(button())
  expect(button()).toBeDisabled()
  rerender(page(next))
  expect(button()).toBeEnabled()
  rerender(page(props))
  fireEvent.click(button())
  expect(await screen.findByText(/当时已登记的数据源覆盖完整/)).toBeVisible()
  await act(async () => { finish() })
  expect(screen.getByRole('status')).toHaveTextContent('当时已登记的数据源覆盖完整')
  rerender(page(next))
  expect(screen.getByRole('status')).toBeEmptyDOMElement()
})

test.each(['COVERAGE_LIMITED', 'COMPLETE'])('本次复核按回执覆盖状态 %s 展示建议与已记录的授权意见', async coverageStatus => {
  const apiRequest = jest.fn<RequestReceipt>().mockResolvedValueOnce({
    task, result: { ...result, decision: { ...decision, coverageStatus, coverageNotice: '律所登记的检索范围' } },
  }).mockResolvedValueOnce({ id: 7, checkId: taskId, decision: 'insufficient_information',
    reviewerName: '本次核查人', createdAt: '2026-12-05T12:00:00Z', notes: '授权披露的复核依据' })
  render(<SavedConflictReceipt {...props} apiRequest={apiRequest} forReview autoOpen />)
  const region = screen.getByRole('region', { name: '本次利冲复核' })
  expect(await screen.findByText('复核依据：授权披露的复核依据')).toBeVisible()
  expect(region).toHaveTextContent('覆盖说明：律所登记的检索范围')
  expect(region).toHaveTextContent(decision.recommendation)
  if (coverageStatus === 'COVERAGE_LIMITED') {
    expect(screen.getByRole('list', { name: '建议人工核对' })).toHaveTextContent('权威台账')
    expect(region).toHaveTextContent('调卷')
    expect(region).toHaveTextContent('双方全称、别名、主体标识及关联方')
  } else expect(screen.queryByRole('list', { name: '建议人工核对' })).toBeNull()
  expect(apiRequest.mock.calls).toEqual([['/conflict/tasks/CCT_1/result'], ['/conflict/tasks/CCT_1/review']])
})
