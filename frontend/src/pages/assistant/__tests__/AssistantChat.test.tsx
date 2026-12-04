import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useAppStore, type User } from '@/stores/useAppStore'
import AssistantChat from '../AssistantChat'

const settings = { configured: true, version: 'v1', model: '模拟模型' }
const title = '工程合同款项争议'
const first = '工程合同款项争议，诉讼地在广州。'
const result = {
  fields: [
    { key: 'title', value: title, quote: title },
    { key: 'jurisdiction', value: '广州', quote: '诉讼地在广州' },
  ],
  questions: ['争议发生在哪一天？'],
}
const button = (name: string) => screen.getByRole('button', { name })
const change = (value: string, name = '初始陈述') =>
  fireEvent.change(screen.getByRole('textbox', { name }), { target: { value } })
const generate = () => fireEvent.click(button('生成接案预览'))
const fill = () => fireEvent.click(button('填入新建接案表单'))
function login(id: string) {
  const payload = btoa(JSON.stringify({ sub: id, exp: Math.floor(Date.now() / 1000) + 600 }))
  act(() => useAppStore.getState().login({ id } as User, `test.${payload}.fixture`))
}
function mount(
  preview = jest.fn().mockResolvedValue(result),
  model = jest.fn().mockResolvedValue(settings),
) {
  const onFillNew = jest.fn()
  const onSettings = jest.fn()
  const api = jest.fn((path, init) => {
    if (path === '/case-intake-assist/model-settings' && init.method === 'GET') return model()
    if (path !== '/case-intake-assist/intake-preview' || init.method !== 'POST')
      throw new Error('unexpected request')
    return preview(JSON.parse(init.body))
  })
  render(
    <AssistantChat
      apiRequest={api}
      onSettings={onSettings}
      onDrafts={jest.fn()}
      onFillNew={onFillNew}
    />,
  )
  return { preview, onFillNew, onSettings, model }
}
async function ready() {
  await screen.findByText(/当前模型/)
  change(first)
}
beforeEach(() => login('A'))
afterEach(() => act(() => useAppStore.getState().logout()))

test('逐字出处、缺项和勾选字段；未匹配或越界的字段不能带入', async () => {
  const mock = jest.fn().mockResolvedValue({
    ...result,
    fields: [
      ...result.fields,
      { key: 'id', value: '旧案编号', quote: title },
      { key: 'description', value: '虚构摘要', quote: '诉讼地北京' },
    ],
  })
  const { onFillNew } = mount(mock)
  await ready()
  generate()
  expect(await screen.findByText('争议发生在哪一天？')).toBeVisible()
  expect(screen.getByText('诉讼地在广州')).toBeVisible()
  expect(screen.getAllByRole('checkbox')).toHaveLength(2)
  expect(mock).toHaveBeenCalledWith({ saved_model_version: 'v1', statements: [first] })
  expect(onFillNew).not.toHaveBeenCalled()
  for (const box of screen.getAllByRole('checkbox')) expect(box).not.toBeChecked()
  expect(button('填入新建接案表单')).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: '案件名称' }))
  fill()
  await waitFor(() => expect(onFillNew).toHaveBeenCalledWith({ title }))
})

test('修改或补充立即撤销候选；迟到的旧请求不会复原候选', async () => {
  let finish!: (value: typeof result) => void
  const preview = jest
    .fn()
    .mockResolvedValueOnce(result)
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    .mockResolvedValue(result)
  const { onFillNew } = mount(preview)
  await ready()
  generate()
  await screen.findByRole('checkbox', { name: '案件名称' })
  fireEvent.click(button('补充陈述'))
  expect(screen.queryByRole('checkbox')).toBeNull()
  change('第一次补充', '补充陈述 1')
  generate()
  await waitFor(() => expect(preview).toHaveBeenCalledTimes(2))
  change('更正后的补充', '补充陈述 1')
  await act(async () => finish(result))
  expect(screen.queryByRole('checkbox')).toBeNull()
  generate()
  await screen.findByRole('checkbox', { name: '案件名称' })
  expect(preview.mock.lastCall[0].statements).toEqual([first, '更正后的补充'])
  expect(onFillNew).not.toHaveBeenCalled()
})

test.each([
  [
    '空结果',
    () => Promise.resolve({ fields: [], questions: ['还需核实哪份合同？'] }),
    /没有可核对原文/,
  ],
  [
    'Key 被拒',
    () => Promise.reject({ code: 'LLM_API_KEY_INVALID', status: 502 }),
    /拒绝了 API Key/,
  ],
  ['限流', () => Promise.reject({ status: 429 }), /已限流/],
  ['预览格式错误', () => Promise.reject({ code: 'LLM_PREVIEW_FORMAT_INVALID' }), /未返回有效的字段预览/],
  ['截断', () => Promise.reject({ code: 'LLM_OUTPUT_TRUNCATED' }), /已达到输出上限/],
  ['空回复', () => Promise.reject({ code: 'LLM_EMPTY_REPLY' }), /返回了空回复/],
  ['超时', () => Promise.reject({ status: 504 }), /答复超时/],
] as const)('%s 保留陈述，仅在确认后以完整原文填写摘要', async (_, run, expected) => {
  const { onFillNew } = mount(jest.fn().mockImplementation(run))
  await ready()
  fireEvent.click(button('补充陈述'))
  change('  新补充。 ', '补充陈述 1')
  generate()
  await screen.findByText(expected)
  expect(screen.getByRole('textbox', { name: '初始陈述' })).toHaveValue(first)
  expect(onFillNew).not.toHaveBeenCalled()
  expect(screen.getByText(/不使用 AI 结果/)).toBeVisible()
  fireEvent.click(button('以原文摘要打开新表单'))
  expect(onFillNew).toHaveBeenCalledWith({ description: first + '\n\n  新补充。 ' })
})

test('回填前版本已变化则清空旧预览和陈述', async () => {
  const { model, onFillNew } = mount()
  await ready()
  generate()
  fireEvent.click(await screen.findByRole('checkbox', { name: '案件名称' }))
  model.mockResolvedValue({ ...settings, version: 'v2' })
  fill()
  await screen.findByText(/模型配置已变更/)
  expect(screen.getByRole('textbox')).toHaveValue('')
  expect(onFillNew).not.toHaveBeenCalled()
  expect(screen.queryByRole('checkbox')).toBeNull()
})

test('切换账号忽略迟到预览，不携带旧案原文', async () => {
  let finish!: (value: typeof result) => void
  const preview = jest.fn().mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve
      }),
  )
  mount(preview)
  await ready()
  generate()
  await waitFor(() => expect(preview).toHaveBeenCalledTimes(1))
  login('B')
  await act(async () => finish(result))
  expect(screen.getByRole('textbox')).toHaveValue('')
  expect(screen.queryByRole('checkbox')).toBeNull()
  expect(screen.queryByRole('button', { name: '以原文摘要打开新表单' })).toBeNull()
})

test('拒绝访问后保留本账号的输入，禁止预览和回填', async () => {
  mount(jest.fn().mockRejectedValue({ status: 403 }))
  await ready()
  generate()
  await screen.findByText(/没有接案助手使用权限/)
  expect(button('生成接案预览')).toBeDisabled()
  expect(screen.queryByRole('button', { name: '以原文摘要打开新表单' })).toBeNull()
  expect(screen.getByRole('textbox')).toHaveValue(first)
})

test('未配置模型可手动带入，离线不发送', async () => {
  const { preview, onFillNew, onSettings } = mount(
    undefined,
    jest.fn().mockResolvedValue({ configured: false }),
  )
  change(first)
  fireEvent.click(await screen.findByRole('button', { name: '前往设置' }))
  expect(onSettings).toHaveBeenCalledTimes(1)
  jest.spyOn(navigator, 'onLine', 'get').mockReturnValue(false)
  fireEvent(window, new Event('offline'))
  expect(button('生成接案预览')).toBeDisabled()
  fireEvent.click(button('以原文摘要打开新表单'))
  expect(onFillNew).toHaveBeenCalledWith({ description: first })
  expect(preview).not.toHaveBeenCalled()
})

test('案件类型显示 OA 中文标签，回填提交原代码，未勾选的字段均不传', async () => {
  const { onFillNew } = mount(
    jest
      .fn()
      .mockResolvedValue({
        fields: [...result.fields, { key: 'caseType', value: 'intellectual', quote: '知识产权' }],
        questions: [],
      }),
  )
  await ready()
  change(first + '案件类型是知识产权。')
  generate()
  await screen.findByRole('checkbox', { name: '案件类型' })
  expect(
    document.querySelector('.ip-field:has([data-field="caseType"]) .ip-value'),
  ).toHaveTextContent('知识产权')
  expect(screen.queryByText('intellectual')).toBeNull()
  for (const box of screen.getAllByRole('checkbox')) expect(box).not.toBeChecked()
  const caseType = screen.getByRole('checkbox', { name: '案件类型' })
  fireEvent.click(caseType)
  expect(button('填入新建接案表单')).toBeEnabled()
  fireEvent.click(caseType)
  expect(button('填入新建接案表单')).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox', { name: '案件类型' }))
  fill()
  await waitFor(() => expect(onFillNew).toHaveBeenCalledWith({ caseType: 'intellectual' }))
})

test.each([
  [() => Promise.reject({ status: 504 }), /读取模型设置超时/],
  [() => Promise.resolve(null), /模型设置未返回有效内容/],
] as const)('模型设置失败时可重新读取，保留原文', async (read, expected) => {
  const model = jest.fn().mockImplementationOnce(read).mockResolvedValue(settings)
  mount(undefined, model)
  change(first)
  await screen.findByText(expected)
  expect(button('生成接案预览')).toBeDisabled()
  fireEvent.click(button('重新读取'))
  await screen.findByText(/当前模型/)
  expect(screen.getByRole('textbox')).toHaveValue(first)
  expect(button('生成接案预览')).toBeEnabled()
})

test('模型返回空响应可选择原文，保留输入', async () => {
  mount(jest.fn().mockResolvedValue(null))
  await ready()
  generate()
  await screen.findByText(/未返回有效的字段预览/)
  expect(button('以原文摘要打开新表单')).toBeEnabled()
  expect(screen.getByRole('textbox')).toHaveValue(first)
})
