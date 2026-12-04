import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useAppStore, type User } from '@/stores/useAppStore'
import AssistantChat from '../AssistantChat'

const settings = { configured: true, version: 'v1', model: '模拟模型' }
const settingsPath = '/case-intake-assist/model-settings'
const input = () => screen.getByRole('textbox')
const submit = () => fireEvent.click(screen.getByRole('button', { name: '发送消息' }))
function login(id: string) {
  const payload = btoa(JSON.stringify({ sub: id, exp: Math.floor(Date.now() / 1000) + 600 }))
  act(() => useAppStore.getState().login({ id } as User, `test.${payload}.fixture`))
}
function mount(
  model = jest.fn().mockResolvedValue(settings),
  chat = jest.fn().mockResolvedValue({ reply: '模拟答复' }),
) {
  const onSettings = jest.fn()
  const onDrafts = jest.fn()
  const api = jest.fn((path, init) => {
    if (path === settingsPath) return model()
    if (path !== '/case-intake-assist/chat') throw new Error('unexpected path')
    return chat(JSON.parse(init.body))
  })
  render(<AssistantChat apiRequest={api} onSettings={onSettings} onDrafts={onDrafts} />)
  return { chat, onSettings, onDrafts }
}
beforeEach(() => login('A'))
afterEach(() => act(() => useAppStore.getState().logout()))

test.each([
  ['LLM_API_KEY_INVALID', 502, /模型服务拒绝了 API Key/],
  ['LLM_RATE_LIMITED', 429, /已限流/],
  ['LLM_NETWORK_ERROR', 504, /答复超时/],
  ['LLM_ORIGIN_MISMATCH', 409, /核对地址/],
  ['ASSISTANT_DISABLED', 403, /没有接案助手使用权限/],
])('%s 恢复本轮输入并提示处置方法', async (code, status, expected) => {
  const chat = jest.fn().mockRejectedValue({ code, status })
  mount(undefined, chat)
  await screen.findByText(/当前模型/)
  fireEvent.change(input(), { target: { value: '  测试案情  ' } })
  submit()
  await screen.findByText(expected as RegExp)
  expect(input()).toHaveValue('  测试案情  ')
  expect(screen.queryByRole('log')).toBeNull()
})

test('请求在途立即显示问题与回复状态，切换账号隔离迟到的答复', async () => {
  let finish!: (value: { reply: string }) => void
  const chat = jest
    .fn()
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    .mockResolvedValue({ reply: '新账号答复' })
  mount(undefined, chat)
  await screen.findByText(/当前模型/)
  fireEvent.change(input(), { target: { value: '旧账号问题' } })
  submit()
  expect(screen.getByRole('log')).toHaveTextContent('旧账号问题')
  expect(screen.getByRole('log')).toHaveTextContent('接案助手正在回复')
  expect(input()).toHaveValue('')
  fireEvent.keyDown(input(), { key: 'Enter', ctrlKey: true })
  await waitFor(() => expect(chat).toHaveBeenCalledTimes(1))
  login('B')
  await screen.findByText(/当前模型/)
  await act(async () => finish({ reply: '旧账号迟到答复' }))
  expect(screen.queryByRole('log')).toBeNull()
  fireEvent.change(input(), { target: { value: '新账号问题' } })
  submit()
  await screen.findByText('新账号答复')
  expect(chat.mock.calls[1][0].messages).toEqual([{ role: 'user', content: '新账号问题' }])
})

test('发送前发现版本变化，清除旧对话和输入，等待新问题', async () => {
  const model = jest.fn().mockResolvedValue(settings)
  const { chat } = mount(model)
  await screen.findByText(/当前模型/)
  fireEvent.change(input(), { target: { value: '原问题' } })
  submit()
  await screen.findByText('模拟答复')
  model.mockResolvedValue({ ...settings, version: 'v2' })
  fireEvent.change(input(), { target: { value: '旧版本追问' } })
  submit()
  await screen.findByText(/旧对话已清除/)
  expect(chat).toHaveBeenCalledTimes(1)
  expect(screen.queryByRole('log')).toBeNull()
  expect(input()).toHaveValue('')
  fireEvent.change(input(), { target: { value: '新问题' } })
  submit()
  await screen.findByText('模拟答复')
  expect(chat.mock.calls[1][0]).toEqual({
    saved_model_version: 'v2',
    messages: [{ role: 'user', content: '新问题' }],
  })
})

test('配置未保存时可编辑并前往设置或草稿', async () => {
  const { onSettings, onDrafts, chat } = mount(jest.fn().mockResolvedValue({ configured: false }))
  fireEvent.change(input(), { target: { value: '准备材料' } })
  fireEvent.click(await screen.findByRole('button', { name: '前往设置' }))
  fireEvent.click(screen.getByRole('button', { name: '接案草稿' }))
  expect(onSettings).toHaveBeenCalledTimes(1)
  expect(onDrafts).toHaveBeenCalledTimes(1)
  expect(screen.getByRole('button', { name: '发送消息' })).toBeDisabled()
  expect(chat).not.toHaveBeenCalled()
})

test('离线不发送，重新联网后由用户手动发送', async () => {
  const { chat } = mount()
  await screen.findByText(/当前模型/)
  const network = jest.spyOn(window.navigator, 'onLine', 'get').mockReturnValue(false)
  fireEvent(window, new Event('offline'))
  fireEvent.change(input(), { target: { value: '断网期间输入' } })
  expect(screen.getByRole('button', { name: '发送消息' })).toBeDisabled()
  network.mockReturnValue(true)
  fireEvent(window, new Event('online'))
  expect(input()).toHaveValue('断网期间输入')
  expect(chat).not.toHaveBeenCalled()
  submit()
  await screen.findByText('模拟答复')
})

test('空答复恢复追问，重试仅携带成功的历史轮次', async () => {
  const chat = jest
    .fn()
    .mockResolvedValueOnce({ reply: '第一轮答复' })
    .mockResolvedValueOnce({ reply: ' ' })
    .mockResolvedValueOnce({ reply: '重试成功' })
  mount(undefined, chat)
  await screen.findByText(/当前模型/)
  fireEvent.change(input(), { target: { value: '第一轮' } })
  submit()
  await screen.findByText('第一轮答复')
  fireEvent.change(input(), { target: { value: '追问' } })
  submit()
  await screen.findByText(/未返回可用文本/)
  expect(input()).toHaveValue('追问')
  submit()
  await screen.findByText('重试成功')
  expect(chat.mock.calls[2][0].messages).toEqual([
    { role: 'user', content: '第一轮' },
    { role: 'assistant', content: '第一轮答复' },
    { role: 'user', content: '追问' },
  ])
})

test('换案开启新对话，下一条消息只携带新案问题', async () => {
  const { chat } = mount()
  await screen.findByText(/当前模型/)
  fireEvent.change(input(), { target: { value: '第一件事' } })
  submit()
  await screen.findByText('模拟答复')
  fireEvent.change(input(), { target: { value: '第二件事' } })
  fireEvent.click(screen.getByRole('button', { name: '开启新对话' }))
  expect(screen.queryByRole('log')).toBeNull()
  expect(input()).toHaveValue('第二件事')
  submit()
  await screen.findByText('模拟答复')
  expect(chat.mock.calls[1][0].messages).toEqual([{ role: 'user', content: '第二件事' }])
})
