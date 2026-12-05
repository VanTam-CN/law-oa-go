import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { useAppStore } from '@/stores/useAppStore'
import { CaseIntakeWorkbench } from '../Batch01Prototype'

jest.mock('@/utils/storage', () => ({
  ...jest.requireActual('@/utils/storage'),
  getToken: () => 'synthetic-session',
  getTokenExpiry: () => Date.now() + 3600000,
  getUserInfo: () => ({ id: '7' }),
}))

jest.mock('@/pages/assistant/AssistantChat', () => ({
  __esModule: true,
  ...jest.requireActual('@/pages/assistant/AssistantChat'),
  default: ({ onFillNew, onFillReviewed, onSettings, onPendingChange }: {
    onFillReviewed: (fields: Record<string, string>, sources: Record<string, unknown>) => void
    onFillNew: (fields: Record<string, string>) => void
    onSettings: () => void
    onPendingChange: (pending: boolean) => void
  }) => (<> <input aria-label='合成复杂整理输入' onChange={e => onPendingChange(Boolean(e.target.value))} />
    <button onClick={onSettings}>测试前往设置</button>
    {['2026-11-20', '2026-11-22'].map((date, i) => <button key={date} onClick={() =>
      onFillReviewed({ description: '已核对的摘要', disputeDate: date }, {
        description: { value: '已核对的摘要', quote: '原陈述中的摘要', sources: [1] },
        disputeDate: { value: date, quote: '争议日期' + date, sources: [i + 1] },
      })}>带入{date}</button>)}
    <button onClick={() => onFillNew({ title: '合成候选', description: '合成陈述', clientId: '999' })}>确认复杂整理</button></>
  ),
}))

const originalFetch = global.fetch

function enter(role: string) {
  useAppStore.setState({ isAuthenticated: true, user: {
    id: '7', username: 'synthetic', roles: [role], permissions: [], role, isActive: true,
    email: 'test@example.invalid', realName: '合成测试', createdAt: '',
  } })
  global.fetch = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [] }) })
  const router = createMemoryRouter([{ path: '/case/create', element: <CaseIntakeWorkbench /> }, { path: '/settings', element: <p>测试设置页</p> }], {
    initialEntries: ['/case/create?coach=talk'],
  })
  return render(<RouterProvider router={router} />)
}

afterEach(() => {
  cleanup()
  global.fetch = originalFetch
  useAppStore.setState({ user: null, isAuthenticated: false })
})

it('explains the assistant handoff and keeps native draft saving available', async () => {
  enter('assistant')
  expect(screen.getByRole('region', { name: '接案办理权限' })).toHaveTextContent('将草稿编号交给负责律师')
  expect(screen.getByRole('button', { name: '保存草稿', exact: true })).toBeEnabled()
  expect(screen.queryByRole('region', { name: '接案办理助手' })).toBeNull()
  expect(screen.queryByRole('button', { name: '保存并进行利益冲突检查' })).toBeNull()
  expect(global.fetch).not.toHaveBeenCalled()
})

it('retains manual values when a complex review is cancelled or its confirmation goes stale', async () => {
  const { container } = enter('lawyer')
  const title = container.querySelector('#intake-title') as HTMLInputElement
  const description = container.querySelector('#intake-description') as HTMLTextAreaElement
  fireEvent.change(title, { target: { value: '手工案名' } })
  fireEvent.click(screen.getByRole('button', { name: '复杂案情整理' }))
  fireEvent.click(screen.getByRole('button', { name: '确认复杂整理' }))
  const dialog = await screen.findByRole('dialog')
  expect(dialog).toHaveTextContent('手工案名')
  expect(dialog).toHaveTextContent('合成候选')
  fireEvent.click(within(dialog).getByRole('button', { name: '保留当前表单' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(title).toHaveValue('手工案名')
  expect(description).toHaveValue('')

  fireEvent.click(screen.getByRole('button', { name: '确认复杂整理' }))
  const second = await screen.findByRole('dialog')
  fireEvent.change(title, { target: { value: '后续人工更正' } })
  fireEvent.click(within(second).getByRole('button', { name: '确认替换并填入' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(title).toHaveValue('后续人工更正')
  expect(description).toHaveValue('')

  fireEvent.change(title, { target: { value: '' } })
  fireEvent.click(screen.getByRole('button', { name: '确认复杂整理' }))
  const emptyFieldReview = await screen.findByRole('dialog')
  expect(emptyFieldReview).toHaveTextContent('案件名称：尚未填写 → 合成候选')
  expect(title).toHaveValue('')
  fireEvent.click(within(emptyFieldReview).getByRole('button', { name: '确认替换并填入' }))
  await waitFor(() => expect(title).toHaveValue('合成候选'))
  expect(description).toHaveValue('合成陈述')
  expect((global.fetch as jest.Mock).mock.calls.every(([, init]) => !init?.method || init.method === 'GET')).toBe(true)
})

const intake = {
  id: '101', created_by: '7', title: '合成草稿', intake_code: 'TEST-101', status: 'draft',
  client_id: 1, case_type: 'civil', description: '合成案情',
  metadata: { business_area: '公司与并购', sub_area: '投资与融资' },
}
const detail = {
  intake, revision: 'legacy-101', has_source_history: false, client: { name: '合成客户' },
  opponent_party: { entity_name: '合成对方', party_role: 'opposing_party', identity_status: '已登记（受保护）' },
}
const ok = (data: unknown) => ({ ok: true, json: async () => ({ data }) })
function serverDrafts(path: string) {
  if (path.endsWith('/case-intakes/101')) return detail
  if (path.includes('/case-intakes?')) return { items: [intake], total: 1 }
  return []
}

it('guards settings and draft recovery for pending complex input on an otherwise empty form', async () => {
  enter('lawyer')
  const confirmLeave = jest.spyOn(window, 'confirm').mockReturnValue(false)
  const fetch = global.fetch as jest.Mock
  fetch.mockImplementation(async (path: string) => ok(serverDrafts(path)))
  fireEvent.click(screen.getByText('复杂案情整理'))
  const input = screen.getByLabelText('合成复杂整理输入')
  fireEvent.change(input, { target: { value: '尚未整理的合成原话' } })
  fireEvent.click(screen.getByText('测试前往设置'))
  expect(confirmLeave).toHaveBeenCalledTimes(1)
  expect(input).toHaveValue('尚未整理的合成原话')
  fireEvent.click(screen.getByText('打开服务端草稿'))
  fireEvent.click(await screen.findByRole('button', { name: '合成草稿' }))
  const dialog = await screen.findByRole('dialog')
  fireEvent.click(within(dialog).getByRole('button', { name: '继续编辑当前内容' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(input).toHaveValue('尚未整理的合成原话')
  fireEvent.change(input, { target: { value: '' } })
  fireEvent.click(screen.getByRole('button', { name: '合成草稿' }))
  await screen.findByText(/当前草稿 · TEST-101/)
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(confirmLeave).toHaveBeenCalledTimes(1)
})

it.each(['save', 'facts-confirmation', 'conflict-check'])(
  'invalidates a checked receipt and requires reopening after a revision conflict during %s', async stage => {
    enter('lawyer')
    let fail = false
    const writes: string[] = []
    const fetch = global.fetch as jest.Mock
    fetch.mockImplementation(async (path: string, init: RequestInit) => {
      if (!init.method || init.method === 'GET') return ok(serverDrafts(path))
      const action = init.method === 'PUT' ? 'save' : path.split('/').pop()!
      writes.push(action)
      if (fail && action === stage) return {
        ok: false, status: 409, json: async () => ({
          success: false, error: { code: 'INTAKE_DRAFT_REVISION_CONFLICT', message: '合成版本冲突' },
        }),
      }
      if (action === 'conflict-check') return ok({
        intake_id: intake.id, revision: '11111111-1111-4111-8111-111111111111',
        taskId: 'SYN-1', result: { decision: { status: 'CLEAR', coverageStatus: 'COMPLETE' } },
      })
      return ok({ ...intake, revision: '22222222-2222-4222-8222-222222222222' })
    })
    fireEvent.click(screen.getByText('打开服务端草稿'))
    fireEvent.click(await screen.findByRole('button', { name: '合成草稿' }))
    const status = within(screen.getByRole('region', { name: '当前草稿利冲检查' }))
    await status.findByText(/当前草稿 · TEST-101/)
    const check = screen.getByRole('button', { name: '保存并进行利益冲突检查' })
    fireEvent.click(check)
    await waitFor(() => expect(status.getByRole('status')).toHaveTextContent('可提交立案审批'))
    expect(writes).toEqual(['facts-confirmation', 'conflict-check'])
    fail = true
    fireEvent.click(stage === 'save' ? screen.getByRole('button', { name: '保存草稿', exact: true }) : check)
    await status.findByText(/原检测回执已失效/)
    expect(status.getByRole('status')).not.toHaveTextContent('可提交立案审批')
    expect(screen.getByRole('button', { name: '提交审批并等待成案' })).toBeDisabled()
    const attempts = writes.length
    fireEvent.click(check)
    expect(writes).toHaveLength(attempts)
    fireEvent.click(screen.getByRole('button', { name: '合成草稿' }))
    await waitFor(() => expect(status.queryByText(/原检测回执已失效/)).toBeNull())
    expect(status.getByRole('status')).toHaveTextContent('尚未完成冲突检测')
  },
)

it('keeps the native validation notice in sync while the lawyer fills missing fields', async () => {
  const { container } = enter('lawyer')
  const region = within(screen.getByRole('region', { name: '当前草稿利冲检查' }))
  fireEvent.click(screen.getByRole('button', { name: '保存并进行利益冲突检查' }))
  expect(await region.findByRole('alert')).toHaveTextContent('案件名称')
  const title = container.querySelector('#intake-title')!
  fireEvent.change(title, { target: { value: '虚构案名' } })
  expect(region.getByRole('alert')).not.toHaveTextContent('案件名称')
  expect(region.getByRole('alert')).toHaveTextContent('负责律师')
  fireEvent.change(title, { target: { value: '' } })
  expect(region.getByRole('alert')).toHaveTextContent('案件名称')
  expect((global.fetch as jest.Mock).mock.calls.every(([, init]) => !init?.method || init.method === 'GET')).toBe(true)
})

it.each(['conflict_ready', 'draft'])('keeps a restored %s receipt separate from a current check', async status => {
  enter('lawyer')
  const fetch = global.fetch as jest.Mock
  fetch.mockImplementation(async (path: string) => ok(path.endsWith('/case-intakes/101')
    ? { ...detail, intake: { ...intake, status, metadata: { ...intake.metadata, conflict_check_id: 'CCT_saved' } } }
    : serverDrafts(path)))
  fireEvent.click(screen.getByText('打开服务端草稿'))
  fireEvent.click(await screen.findByRole('button', { name: '合成草稿' }))
  await screen.findByText(/当前草稿 · TEST-101/)
  const receipt = screen.queryByRole('button', { name: '查看上次检测回执' })
  if (status === 'conflict_ready') {
    expect(receipt).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: '查看待补项' }))
    fireEvent.click(screen.getByRole('button', { name: '定位到上次检测回执' }))
    await waitFor(() => expect(receipt).toHaveFocus())
  } else {
    expect(receipt).toBeNull()
  }
  expect(screen.getByRole('button', { name: '提交审批并等待成案' })).toBeDisabled()
  expect(fetch.mock.calls.every(([path, init]) => !path.includes('/result') && (!init?.method || init.method === 'GET'))).toBe(true)
})

it('restores confirmed quotes, drops only the manually edited source and sends a field-level removal', async () => {
  const { container } = enter('lawyer')
  const reviewed = {
    description: { value: intake.description, quote: '最初陈述中的案情', sources: [1] },
    disputeDate: { value: '2026-11-20', quote: '争议发生于11月20日', sources: [1] },
    representationNote: { value: '代理被告', quote: '我方代理被告', sources: [2] },
  }
  const writes: Record<string, unknown>[] = []
  const fetch = global.fetch as jest.Mock
  fetch.mockImplementation(async (path: string, init: RequestInit) => {
    if (init.method === 'PUT') {
      writes.push(JSON.parse(String(init.body)))
      return ok({ ...intake, revision: 'changed-revision' })
    }
    return ok(path.endsWith('/case-intakes/101')
      ? { ...detail, intake: { ...intake, metadata: { ...intake.metadata,
        dispute_date: reviewed.disputeDate.value, representation_note: reviewed.representationNote.value } }, reviewed_sources: reviewed }
      : serverDrafts(path))
  })
  fireEvent.click(screen.getByText('打开服务端草稿'))
  fireEvent.click(await screen.findByRole('button', { name: '合成草稿' }))
  const sources = await screen.findByRole('region', { name: '已核对字段出处' })
  expect(sources).toHaveTextContent(reviewed.disputeDate.quote)
  const date = container.querySelector('#intake-dispute-date')!
  fireEvent.change(date, { target: { value: '2026-11-22' } })
  fireEvent.change(date, { target: { value: '2026-11-20' } })
  expect(sources).not.toHaveTextContent(reviewed.disputeDate.quote)
  expect(sources).toHaveTextContent(reviewed.description.quote)
  expect(sources).toHaveTextContent(reviewed.representationNote.quote)
  fireEvent.click(screen.getByRole('button', { name: '保存草稿', exact: true }))
  await waitFor(() => expect(writes).toHaveLength(1))
  expect(writes[0].reviewed_sources).toEqual({ disputeDate: null })
})

it('applying only a later date correction leaves manual summary edits in the native form', async () => {
  const { container } = enter('lawyer')
  fireEvent.click(screen.getByText('复杂案情整理'))
  fireEvent.click(screen.getByText('带入2026-11-20'))
  const first = await screen.findByRole('dialog')
  fireEvent.click(within(first).getByText('确认替换并填入'))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  const description = container.querySelector('#intake-description')!
  fireEvent.change(description, { target: { value: '律师后续手填的摘要' } })
  fireEvent.click(screen.getByText('带入2026-11-22'))
  const next = await screen.findByRole('dialog')
  expect(next).not.toHaveTextContent('案情摘要')
  fireEvent.click(within(next).getByText('确认替换并填入'))
  await waitFor(() => expect(container.querySelector('#intake-dispute-date')).toHaveValue('2026-11-22'))
  expect(description).toHaveValue('律师后续手填的摘要')
  expect(container.querySelector('[data-intake-source=description]')).toBeNull()
})

it('核对上次回执后只用当前版本复查一次，重开后分别查看新旧任务', async () => {
  const { container } = enter('lawyer')
  const first = 'CCT_first', second = 'CCT_second'
  const revision = '11111111-1111-4111-8111-111111111111'
  const nextRevision = '22222222-2222-4222-8222-222222222222'
  let completed = false
  const writes: Array<[string, string, string, string]> = []
  const request = global.fetch as jest.Mock
  request.mockImplementation(async (path: string, init: RequestInit) => {
    if (init.method && init.method !== 'GET') {
      const headers = new Headers(init.headers)
      writes.push([init.method, path, headers.get('X-Intake-Revision')!, headers.get('X-Previous-Check-Id')!])
      completed = true
      return ok({ intake_id: intake.id, revision: nextRevision, taskId: second,
        result: { checkId: second, decision: { status: 'REVIEW_REQUIRED', coverageStatus: 'COMPLETE' } } })
    }
    if (path.endsWith('/conflict-history')) return ok({ records: [
      { check_id: second, intake_revision: revision, status: 'COMPLETED' },
      { check_id: first, intake_revision: 'legacy-101', status: 'COMPLETED' },
    ] })
    if (path.endsWith('/result')) {
      const id = path.split('/').at(-2)
      return ok({ task: { intakeId: intake.id, taskId: id, checkId: id, status: 'COMPLETED' },
        result: { checkId: id, decision: { status: id === first ? 'CLEAR' : 'REVIEW_REQUIRED', coverageStatus: 'COMPLETE' } } })
    }
    if (path.endsWith('/case-intakes/101')) return ok({ ...detail, intake: { ...intake, status: 'conflict_ready',
      metadata: { ...intake.metadata, conflict_check_id: completed ? second : first } }, revision: completed ? nextRevision : revision })
    return ok(serverDrafts(path))
  })
  fireEvent.click(screen.getByText('打开服务端草稿'))
  const openDraft = await screen.findByRole('button', { name: '合成草稿' })
  fireEvent.click(openDraft)
  await screen.findByText(/当前草稿 · TEST-101/)
  fireEvent.change(container.querySelector('#intake-coach-command')!, { target: { value: '帮我再查一次利冲' } })
  fireEvent.click(container.querySelector('#intake-coach-send')!)
  expect(await screen.findByText('历史决策：上次检测未发现可识别冲突')).toBeVisible()
  expect(writes).toEqual([])
  const confirm = screen.getByRole('button', { name: '确认并再次查利冲' })
  fireEvent.click(confirm)
  fireEvent.click(confirm)
  await waitFor(() => expect(writes).toEqual([['POST', '/api/v1/case-intakes/101/conflict-check', revision, first]]))
  await waitFor(() => expect(screen.getByRole('button', { name: '保存并退出' })).toBeEnabled())
  fireEvent.click(openDraft)
  await screen.findByRole('button', { name: '查看上次检测回执' })
  fireEvent.click(screen.getByRole('button', { name: '查看历次检测回执' }))
  const history = within(await screen.findByRole('region', { name: '历次检测回执' }))
  const buttons = await history.findAllByRole('button', { name: /^查看回执 / })
  expect(buttons.map(b => b.textContent)).toEqual(['查看回执 ' + second, '查看回执 ' + first])
  fireEvent.click(buttons[0])
  expect(await history.findByText('历史决策：待独立人工复核')).toBeVisible()
  fireEvent.click(buttons[1])
  expect(await history.findByText('历史决策：上次检测未发现可识别冲突')).toBeVisible()
  expect(history.queryByText('历史决策：待独立人工复核')).toBeNull()
  expect(writes).toHaveLength(1)
})
