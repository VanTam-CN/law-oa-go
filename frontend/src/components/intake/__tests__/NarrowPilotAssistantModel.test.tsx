import React from 'react'
import { setToken } from '@/utils/storage'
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
  fireEvent.change(screen.getByLabelText('模型 Base URL'), { target: { value: llm.base_url } })
  fireEvent.change(screen.getByLabelText('模型名'), { target: { value: llm.model } })
  fireEvent.change(screen.getByLabelText('模型 API Key'), { target: { value: llm.api_key } })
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

test('系统设置无需选择草稿，保存的个人连接可在助手使用，退出后会清除', async () => {
  setToken(`test.${btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 600 }))}.fixture`)
  useAppStore.setState({ user: { id: 1 } as any, isAuthenticated: true })
  const api = modelApi()
  const shared = { apiRequest: api, onApply: jest.fn(), initialMode: 'provider' as const, description: '' }
  const settings = <NarrowPilotAssistant {...shared} settingsOnly intakeId='' revision='' />
  const view = render(settings)
  await screen.findByLabelText('模型 API Key')
  await fillProviderSettings()
  fireEvent.click(screen.getByRole('button', { name: '保存模型设置' }))
  expect(await screen.findByText(/已保存到本次登录/)).toBeInTheDocument()
  expect((api as jest.Mock).mock.calls.every(([path]) => path.endsWith('/capabilities'))).toBe(true)
  view.unmount()
  const draft = render(<NarrowPilotAssistant {...shared} intakeId='intake-1' revision='revision-1' onOpenModelSettings={jest.fn()} />)
  expect(await screen.findByText('当前模型 · model-test')).toBeInTheDocument()
  expect(screen.queryByLabelText('模型 API Key')).toBeNull()
  draft.unmount()
  act(() => useAppStore.setState({ user: null, isAuthenticated: false }))
  act(() => useAppStore.setState({ user: { id: 1 } as any, isAuthenticated: true }))
  render(settings)
  expect(await screen.findByLabelText('模型 API Key')).toHaveValue('')
})
