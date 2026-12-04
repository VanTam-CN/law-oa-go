import React from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { NarrowPilotAssistant } from '../NarrowPilotAssistant'
import { useAppStore } from '@/stores/useAppStore'

type ApiFn = React.ComponentProps<typeof NarrowPilotAssistant>['apiRequest']
const llm = { base_url: 'https://provider.example/v1', model: 'model-test', api_key: 'secret-test-key' }

const candidate = (id: string, description: string, follow_up: string, text: string) => ({
  id,
  description,
  follow_up,
  sources: [
    { id: `${id}-source`, kind: 'user_input', text, turn: 1 },
    { id: `${id}-model`, kind: 'model_follow_up', text: '不应标为事实来源' },
  ],
})

function Harness({
  apiRequest,
  onUnsentInputChange,
  onInvalidate,
}: {
  apiRequest: ApiFn
  onUnsentInputChange?: jest.Mock
  onInvalidate?: jest.Mock
}) {
  const [description, setDescription] = React.useState('已应用摘要')
  return (
    <>
      <textarea aria-label='案情摘要' value={description} onChange={(event) => setDescription(event.target.value)} />
      <NarrowPilotAssistant
        initialMode='provider'
        intakeId='intake-1'
        revision='revision-1'
        description={description}
        apiRequest={apiRequest}
        onApply={(value) => setDescription(value)}
        onInvalidate={onInvalidate}
        onUnsentInputChange={onUnsentInputChange}
      />
    </>
  )
}

function modelApi(overrides: Record<string, (init?: RequestInit) => unknown> = {}): ApiFn {
  let turn = 0
  const api = jest.fn((path: string, init?: RequestInit) => {
    const method = init?.method || 'GET'
    const key = `${method} ${path}`
    if (key === 'GET /case-intake-assist/capabilities') return Promise.resolve({ enabled: true })
    if (key === 'GET /case-intakes/intake-1/source-snapshots/revision-1') return Promise.resolve({ source: null })
    if (overrides[key]) return Promise.resolve(overrides[key](init))
    if (key === 'POST /case-intake-assist/contexts') {
      return Promise.resolve({ id: 'ctx-1', context_version: 1, expires_at: new Date(Date.now() + 60_000).toISOString(), candidate: null })
    }
    if (key === 'POST /case-intake-assist/model-test') return Promise.resolve({ connected: true })
    if (key === 'POST /case-intake-assist/contexts/ctx-1/turns') {
      turn++
      return Promise.resolve({
        id: 'ctx-1',
        context_version: turn + 1,
        expires_at: new Date(Date.now() + 60_000).toISOString(),
        candidate: turn === 1
          ? candidate('candidate-1', '第一轮摘要候选', '日期是周三吗？', '第一轮律师原话')
          : candidate('candidate-2', '更正后的摘要候选', '已按更正更新。', '第二轮律师更正'),
      })
    }
    if (key === 'GET /case-intake-assist/contexts/ctx-1') {
      return Promise.resolve({
        id: 'ctx-1', context_version: turn + 1,
        expires_at: new Date(Date.now() + 60_000).toISOString(),
        candidate: candidate('candidate-2', '更正后的摘要候选', '已按更正更新。', '第二轮律师更正'),
      })
    }
    throw new Error(`unexpected api call: ${key}`)
  })
  return api as unknown as ApiFn
}

async function fillProviderSettings() {
  await act(async () => {
    fireEvent.change(screen.getByLabelText('模型 Base URL'), { target: { value: llm.base_url } })
    fireEvent.change(screen.getByLabelText('模型名'), { target: { value: llm.model } })
    fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: llm.api_key } })
  })
}

beforeEach(() => {
  useAppStore.setState({ user: null, isAuthenticated: false })
})

test('provider 入口直接显示设置；连接测试只发送 llm 配置且不落浏览器存储', async () => {
  const api = modelApi()
  const storageWrite = jest.spyOn(Storage.prototype, 'setItem')
  render(<Harness apiRequest={api} />)
  await screen.findByLabelText('模型设置')
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '本轮律师原话不应发给测试接口' } })
  fireEvent.click(screen.getByRole('button', { name: '测试连接' }))

  await screen.findByRole('status')
  const testCall = (api as jest.Mock).mock.calls.find(([path, init]) =>
    path === '/case-intake-assist/model-test' && init?.method === 'POST',
  )
  expect(testCall).toBeDefined()
  expect(JSON.parse(String(testCall?.[1]?.body))).toEqual({ llm })
  expect(String(testCall?.[1]?.body)).not.toContain('本轮律师原话')
  expect(storageWrite).not.toHaveBeenCalledWith(expect.any(String), expect.stringContaining(llm.api_key))
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('本轮律师原话不应发给测试接口')
  storageWrite.mockRestore()
})

test('两轮补充更正分别显示原话、追问、候选与律师来源，并向 Turn 发送本轮及 llm', async () => {
  const api = modelApi()
  render(<Harness apiRequest={api} />)
  await screen.findByLabelText('模型设置')
  await fillProviderSettings()
  expect(screen.getByText(/历轮原话.*上轮追问/)).toBeInTheDocument()

  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '第一轮律师原话' } })
  fireEvent.click(screen.getByRole('button', { name: '发送原话并生成候选' }))
  await screen.findByText('第一轮摘要候选')
  expect(screen.getByText('日期是周三吗？')).toBeInTheDocument()
  expect(screen.getByText('本轮律师原话')).toBeInTheDocument()
  expect(screen.getByText('https://provider.example')).toBeInTheDocument()
  expect(screen.queryByText('不应标为事实来源')).not.toBeInTheDocument()
  expect(screen.getAllByText('第一轮摘要候选')).toHaveLength(1)

  expect(screen.getByLabelText('第 2 轮补充或更正')).toBeInTheDocument()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '下周三' } })
  fireEvent.click(screen.getByRole('button', { name: '发送第 2 轮补充或更正' }))
  await screen.findByText('更正后的摘要候选')
  expect(screen.getByLabelText('第 3 轮补充或更正')).toBeInTheDocument()
  expect(screen.getByText('第 1 轮')).toBeInTheDocument()
  expect(screen.getAllByText('第一轮律师原话')).toHaveLength(2)
  expect(screen.getByText('下周三')).toBeInTheDocument()
  expect(screen.getAllByText('第一轮摘要候选')).toHaveLength(1)
  expect(screen.getAllByText('更正后的摘要候选')).toHaveLength(1)

  const turnCalls = (api as jest.Mock).mock.calls.filter(([path, init]) => path.endsWith('/turns') && init?.method === 'POST')
  expect(turnCalls).toHaveLength(2)
  expect(JSON.parse(String(turnCalls[0][1]?.body))).toMatchObject({ text: '第一轮律师原话', llm })
  expect(JSON.parse(String(turnCalls[1][1]?.body))).toMatchObject({ text: '下周三', llm })
  expect(String(turnCalls[1][1]?.body)).not.toContain('第一轮律师原话')
})

test('切换到跨 origin 地址清空 Key、连接状态、对话、候选和未发送文案但保留已应用摘要', async () => {
  const api = modelApi()
  const unsentChange = jest.fn()
  const invalidate = jest.fn()
  render(<Harness apiRequest={api} onUnsentInputChange={unsentChange} onInvalidate={invalidate} />)
  await fillProviderSettings()
  fireEvent.click(screen.getByRole('button', { name: '测试连接' }))
  await screen.findByRole('status')
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '尚未发送的更正' } })
  fireEvent.change(screen.getByLabelText('模型 Base URL'), { target: { value: 'https://other-provider.example/v1' } })

  await waitFor(() => expect(screen.getByLabelText('模型 API Key')).toHaveValue(''))
  expect(screen.getByLabelText('模型名')).toHaveValue('')
  expect(screen.queryByText(/连接测试通过/)).not.toBeInTheDocument()
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('')
  expect(screen.queryByText('尚未发送的更正')).not.toBeInTheDocument()
  expect(screen.getByLabelText('案情摘要')).toHaveValue('已应用摘要')
  expect(screen.getByText(/已写入案情摘要保留/)).toBeInTheDocument()
  expect(unsentChange).toHaveBeenLastCalledWith('', false)
  expect(invalidate).toHaveBeenCalled()
})

test('账号切换时清空 Key、对话历史和父页未发送副本', async () => {
  const api = modelApi()
  const unsentChange = jest.fn()
  render(<Harness apiRequest={api} onUnsentInputChange={unsentChange} />)
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '切账号前的律师原话' } })
  act(() => useAppStore.setState({ user: { id: 1 } as any, isAuthenticated: true }))
  await waitFor(() => expect(screen.getByLabelText('模型 API Key')).toHaveValue(''))
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('')
  expect(screen.getByLabelText('案情摘要')).toHaveValue('已应用摘要')
  expect(unsentChange).toHaveBeenLastCalledWith('', false)
})

test('TURN_IN_PROGRESS 保留上下文和重试键，稍后重试复用 context ID 与 request_id', async () => {
  let attempts = 0
  const api = modelApi({
    'POST /case-intake-assist/contexts/ctx-1/turns': () => {
      attempts++
      if (attempts === 1) return Promise.reject(Object.assign(new Error('untrusted upstream detail'), { code: 'TURN_IN_PROGRESS' }))
      return {
        id: 'ctx-1', context_version: 2,
        expires_at: new Date(Date.now() + 60_000).toISOString(),
        candidate: candidate('candidate-1', '重试后的候选', '请核对日期。', '这轮原话'),
      }
    },
  })
  render(<Harness apiRequest={api} />)
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '这轮原话' } })
  fireEvent.click(screen.getByRole('button', { name: '发送原话并生成候选' }))
  await screen.findByText('上一轮仍在处理，请稍后重试。已保留本次会话和重试键。')
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('这轮原话')
  expect(screen.queryByText(/secret-test-key upstream detail/)).not.toBeInTheDocument()

  fireEvent.click(screen.getByRole('button', { name: '重试本轮' }))
  await screen.findByText('重试后的候选')
  const calls = (api as jest.Mock).mock.calls
  expect(calls.filter(([path, init]) => path === '/case-intake-assist/contexts' && init?.method === 'POST')).toHaveLength(1)
  const turnBodies = calls.filter(([path, init]) => path.endsWith('/turns') && init?.method === 'POST')
    .map(([, init]) => JSON.parse(String(init?.body)))
  expect(turnBodies).toHaveLength(2)
  expect(turnBodies[1]).toEqual(turnBodies[0])
  expect(turnBodies[0]).toMatchObject({ text: '这轮原话', llm })
})

test('离开 provider 清除首轮失败时保留的原话、Key、重试和 context；旧版不会收到该原话', async () => {
  const api = modelApi({
    'POST /case-intake-assist/contexts/ctx-1/turns': () =>
      Promise.reject(Object.assign(new Error('private upstream detail'), { code: 'LLM_NETWORK_ERROR' })),
  })
  render(<Harness apiRequest={api} />)
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '失败后未发送的更正' } })
  fireEvent.click(screen.getByRole('button', { name: '发送原话并生成候选' }))
  await screen.findByRole('button', { name: '重试本轮' })
  fireEvent.click(screen.getByLabelText('旧版内置整理模式'))

  await screen.findByRole('button', { name: '开始摘要整理' })
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('')
  expect(screen.getByLabelText('案情摘要')).toHaveValue('已应用摘要')
  expect(screen.queryByText('失败后未发送的更正')).not.toBeInTheDocument()
  expect((api as jest.Mock).mock.calls.filter(([path]) => path.endsWith('/turns'))).toHaveLength(1)

  fireEvent.click(screen.getByLabelText('OpenAI 兼容模型'))
  await waitFor(() => expect(screen.getByLabelText('模型 API Key')).toHaveValue(''))
  expect(screen.queryByRole('button', { name: '重试本轮' })).not.toBeInTheDocument()
})

test('把 API Key 误贴到 Base URL 或原话时在请求前拦截', async () => {
  const api = modelApi()
  render(<Harness apiRequest={api} />)
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('模型 Base URL'), {
    target: { value: `https://provider.example/v1/${llm.api_key}` },
  })
  fireEvent.change(screen.getByLabelText('模型名'), { target: { value: llm.model } })
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: llm.api_key } })
  expect(screen.getByRole('button', { name: '测试连接' })).toBeDisabled()
  expect((api as jest.Mock).mock.calls.some(([path]) => path === '/case-intake-assist/model-test')).toBe(false)

  fireEvent.change(screen.getByLabelText('模型 Base URL'), { target: { value: 'https://provider.example/v1' } })
  fireEvent.change(screen.getByLabelText('模型名'), { target: { value: llm.model } })
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: llm.api_key } })
  fireEvent.change(screen.getByLabelText('摘要对话输入'), {
    target: { value: '文件摘要：0123456789abcdef0123456789abcdef01234567' },
  })
  expect(screen.getByRole('button', { name: '发送原话并生成候选' })).toBeEnabled()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: `原话包含 ${llm.api_key}` } })
  expect(screen.getByRole('button', { name: '发送原话并生成候选' })).toBeDisabled()
  expect((api as jest.Mock).mock.calls.some(([path]) => path.endsWith('/turns'))).toBe(false)
})

test('失权时清空当前候选和历史轮次，不展示 Key 或上游原始错误', async () => {
  const api = modelApi({
    'GET /case-intake-assist/contexts/ctx-1': () => Promise.reject(Object.assign(
      new Error('raw upstream response contains secret-test-key'), { code: 'OBJECT_ACCESS_DENIED' },
    )),
  })
  render(<Harness apiRequest={api} />)
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '有权时的律师原话' } })
  fireEvent.click(screen.getByRole('button', { name: '发送原话并生成候选' }))
  await screen.findByText('第一轮摘要候选')
  fireEvent.click(screen.getByLabelText('已核对来源'))
  fireEvent.click(screen.getByRole('button', { name: '应用摘要' }))

  await waitFor(() => expect(screen.getByLabelText('模型 API Key')).toHaveValue(''))
  expect(screen.queryByText('第一轮摘要候选')).not.toBeInTheDocument()
  expect(screen.queryByText('有权时的律师原话')).not.toBeInTheDocument()
  expect(screen.queryByText(/raw upstream response|secret-test-key/)).not.toBeInTheDocument()
  expect(screen.getByLabelText('案情摘要')).toHaveValue('已应用摘要')
})

test('HTTPS 校验失败时不请求连接测试；旧版默认按钮 aria 名保持兼容', async () => {
  const api = modelApi()
  const { unmount } = render(<Harness apiRequest={api} />)
  await fillProviderSettings()
  fireEvent.change(screen.getByLabelText('模型 Base URL'), { target: { value: 'http://provider.example/v1' } })
  fireEvent.change(screen.getByLabelText('模型名'), { target: { value: 'model-test' } })
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: 'secret-test-key' } })
  expect(screen.getByText(/只接受 HTTPS Base URL/)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: '测试连接' })).toBeDisabled()
  expect((api as jest.Mock).mock.calls.some(([path]) => path === '/case-intake-assist/model-test')).toBe(false)
  unmount()

  render(<NarrowPilotAssistant
    intakeId='intake-1'
    revision='revision-1'
    description=''
    apiRequest={api}
    onApply={() => {}}
  />)
  await screen.findByRole('button', { name: '开始摘要整理' })
  expect(screen.getByRole('radio', { name: '旧版内置整理模式' })).toBeChecked()
})

const settingsPath = '/case-intake-assist/model-settings'
const publicSettings = { configured: true, base_url: llm.base_url, model: llm.model, version: 'v1' }
const conflict = Object.assign(new Error('private upstream detail'), { code: 'MODEL_SETTINGS_CHANGED', status: 409 })
const button = (name: string) => screen.getByRole('button', { name })
function login(actor = 1) {
  const payload = btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 600, sub: actor }))
  act(() => useAppStore.getState().login({ id: actor } as any, `test.${payload}.fixture`))
}
function managedPage(apiRequest: ApiFn, settingsOnly = true) {
  return <NarrowPilotAssistant apiRequest={apiRequest} settingsOnly={settingsOnly} initialMode='provider'
    intakeId={settingsOnly ? '' : 'intake-1'} revision={settingsOnly ? '' : 'revision-1'} description=''
    onApply={jest.fn()} onOpenModelSettings={settingsOnly ? undefined : jest.fn()} />
}
function bodies(api: ApiFn, method: string, path: string) {
  return (api as jest.Mock).mock.calls.filter(([p, init]) => p === path && init?.method === method)
    .map(([, init]) => JSON.parse(init.body))
}

test('创建、重登读取、临时测试、版本替换及删除均绑定当前配置', async () => {
  login()
  let stored: { configured: boolean; base_url?: string; model?: string; version?: string } = { configured: false }
  const api = modelApi({
    [`GET ${settingsPath}`]: () => stored,
    [`PUT ${settingsPath}`]: init => {
      const { base_url, model } = JSON.parse(String(init?.body))
      return (stored = { configured: true, base_url, model, version: stored.configured ? 'v2' : 'v1' })
    },
    [`DELETE ${settingsPath}`]: () => (stored = { configured: false }),
  })
  const view = render(managedPage(api))
  await screen.findByText('尚未配置个人模型')
  await fillProviderSettings()
  fireEvent.click(button('保存模型设置'))
  await screen.findByText('个人模型设置已保存。')
  expect(bodies(api, 'PUT', settingsPath)).toEqual([{ ...llm, expected_version: '' }])
  expect(screen.getByLabelText('模型 API Key')).toHaveValue('')
  view.unmount()
  act(() => useAppStore.getState().logout())
  login()
  render(managedPage(api))
  await screen.findByText('当前模型 · model-test')
  expect(screen.getByLabelText('模型 API Key')).toHaveValue('')
  expect(button('保存模型设置')).toBeDisabled()
  fireEvent.click(button('测试连接'))
  await screen.findByText('连接测试通过。')
  expect(bodies(api, 'POST', '/case-intake-assist/model-test')).toEqual([{ saved_model_version: 'v1' }])
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: 'unsent-key' } })
  fireEvent.change(screen.getByLabelText('模型 Base URL'), { target: { value: 'https://other.example/v1' } })
  fireEvent.change(screen.getByLabelText('模型名'), { target: { value: 'new-model' } })
  expect(screen.getByLabelText('模型 API Key')).toHaveValue('')
  expect(button('保存模型设置')).toBeDisabled()
  expect(button('测试连接')).toBeDisabled()
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: 'new-key' } })
  fireEvent.click(button('测试连接'))
  await screen.findByText('连接测试通过。')
  const replacement = { base_url: 'https://other.example/v1', model: 'new-model', api_key: 'new-key' }
  expect(bodies(api, 'POST', '/case-intake-assist/model-test')[1]).toEqual({ llm: replacement })
  expect(bodies(api, 'PUT', settingsPath)).toHaveLength(1)
  fireEvent.click(button('保存模型设置'))
  await screen.findByText('个人模型设置已保存。')
  expect(bodies(api, 'PUT', settingsPath)[1]).toEqual({ ...replacement, expected_version: 'v1' })
  fireEvent.click(button('删除模型配置'))
  await screen.findByText('个人模型配置已删除。')
  expect(bodies(api, 'DELETE', settingsPath)).toEqual([{ expected_version: 'v2' }])
  for (const label of ['模型 Base URL', '模型名', '模型 API Key']) expect(screen.getByLabelText(label)).toHaveValue('')
  expect(button('测试连接')).toBeDisabled()
  expect(JSON.stringify((api as jest.Mock).mock.calls)).not.toContain('unsent-key')
})

test.each(['PUT', 'DELETE'])('%s 发生并发冲突后必须重新读取，不能重发旧请求', async method => {
  login()
  let reads = 0
  const api = modelApi({
    [`GET ${settingsPath}`]: () => (++reads === 1 ? publicSettings : { ...publicSettings, version: 'v2', model: 'other-tab' }),
    [`${method} ${settingsPath}`]: () => Promise.reject({ status: 409 }),
  })
  render(managedPage(api))
  await screen.findByText('当前模型 · model-test')
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: 'replacement-key' } })
  fireEvent.click(button(method === 'PUT' ? '保存模型设置' : '删除模型配置'))
  await screen.findByText(/模型配置已变更/)
  expect(reads).toBe(1)
  expect(screen.queryByLabelText('保存模型设置')).toBeNull()
  fireEvent.click(button('重新加载配置'))
  await screen.findByText('当前模型 · other-tab')
  expect(screen.getByLabelText('模型 API Key')).toHaveValue('')
  expect(bodies(api, method, settingsPath)).toHaveLength(1)
})

test('托管对话仅发送固定版本，冲突后清理上下文并禁止回退', async () => {
  login()
  let changed = false
  const path = '/case-intake-assist/contexts/ctx-1/turns'
  const api = modelApi({
    [`GET ${settingsPath}`]: () => changed ? { configured: false } : publicSettings,
    [`POST ${path}`]: () => changed ? Promise.reject(conflict) : {
      id: 'ctx-1', context_version: 2, expires_at: new Date(Date.now() + 60_000).toISOString(),
      candidate: candidate('c', '待清除的候选', '下一轮', '第一轮'),
    },
  })
  render(managedPage(api, false))
  await screen.findByText('当前模型 · model-test')
  expect(screen.queryByRole('radio', { name: '旧版内置整理模式' })).toBeNull()
  expect(screen.queryByLabelText('模型 API Key')).toBeNull()
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '第一轮' } })
  fireEvent.click(button('发送原话并生成候选'))
  await screen.findByText('待清除的候选')
  changed = true
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '第二轮' } })
  fireEvent.click(button('发送第 2 轮补充或更正'))
  await screen.findByText(/旧对话已清除/)
  expect(screen.queryByText('待清除的候选')).toBeNull()
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('')
  for (const body of bodies(api, 'POST', path)) {
    expect(body).toEqual({ saved_model_version: 'v1', request_id: expect.any(String), text: expect.any(String), expected_context_version: expect.any(Number) })
  }
  fireEvent.click(button('重新加载配置'))
  await screen.findByText('尚未配置个人模型')
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '未发送' } })
  expect(button('发送原话并生成候选')).toBeDisabled()
  expect(bodies(api, 'POST', path)).toHaveLength(2)
})

test('读取失败有重试入口，切换账号后丢弃旧账号迟到的保存结果', async () => {
  login()
  let reads = 0
  let complete!: (value: typeof publicSettings) => void
  const api = modelApi({
    [`GET ${settingsPath}`]: () => ++reads === 1 ? Promise.reject(new Error(llm.api_key)) : { configured: false },
    [`PUT ${settingsPath}`]: () => new Promise(resolve => { complete = resolve }),
  })
  render(managedPage(api))
  await screen.findByText(/无法确认个人模型配置/)
  expect(screen.queryByText(llm.api_key)).toBeNull()
  fireEvent.click(button('重新加载配置'))
  await screen.findByText('尚未配置个人模型')
  await fillProviderSettings()
  fireEvent.click(button('保存模型设置'))
  login(2)
  await screen.findByText('尚未配置个人模型')
  await act(async () => { complete(publicSettings) })
  expect(screen.getByLabelText('模型名')).toHaveValue('')
  expect(screen.getByLabelText('模型 API Key')).toHaveValue('')
  expect(screen.queryByText('个人模型设置已保存。')).toBeNull()
})

test('已保存连接测试遇到版本冲突，清空旧配置并等待重新读取', async () => {
  login()
  const api = modelApi({
    [`GET ${settingsPath}`]: () => publicSettings,
    'POST /case-intake-assist/model-test': () => Promise.reject(conflict),
  })
  render(managedPage(api))
  await screen.findByText('当前模型 · model-test')
  fireEvent.click(button('测试连接'))
  await screen.findByText(/模型配置已变更/)
  expect(screen.queryByText(/private upstream detail/)).toBeNull()
  expect(bodies(api, 'POST', '/case-intake-assist/model-test')).toEqual([{ saved_model_version: 'v1' }])
  expect(button('重新加载配置')).toBeEnabled()
})

test('旧账号的建会话响应迟到时不向新账号发送律师原话', async () => {
  login()
  let finish!: (value: object) => void
  const api = modelApi({
    [`GET ${settingsPath}`]: () => useAppStore.getState().user?.id === 1 ? publicSettings : { configured: false },
    'POST /case-intake-assist/contexts': () => new Promise(resolve => { finish = resolve }),
  })
  render(managedPage(api, false))
  await screen.findByText('当前模型 · model-test')
  fireEvent.change(screen.getByLabelText('摘要对话输入'), { target: { value: '旧账号的保密原话' } })
  fireEvent.click(button('发送原话并生成候选'))
  login(2)
  await screen.findByText('尚未配置个人模型')
  await act(async () => { finish({ id: 'old-context', context_version: 1 }) })
  expect(screen.getByLabelText('摘要对话输入')).toHaveValue('')
  expect(JSON.stringify((api as jest.Mock).mock.calls)).not.toContain('旧账号的保密原话')
  expect((api as jest.Mock).mock.calls.some(([path]) => path.endsWith('/turns'))).toBe(false)
})
