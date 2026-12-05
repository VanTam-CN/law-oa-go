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
  default: ({ onFillNew, onSettings, onPendingChange }: {
    onFillNew: (fields: Record<string, string>) => void
    onSettings: () => void
    onPendingChange: (pending: boolean) => void
  }) => (<> <input aria-label='合成复杂整理输入' onChange={e => onPendingChange(Boolean(e.target.value))} />
    <button onClick={onSettings}>测试前往设置</button>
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
  fireEvent.change(container.querySelector('#intake-coach-command')!, { target: { value: '查利冲' } })
  fireEvent.click(container.querySelector('#intake-coach-send')!)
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
