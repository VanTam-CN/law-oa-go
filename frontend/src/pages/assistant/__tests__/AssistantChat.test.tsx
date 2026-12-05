import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState, type PropsWithChildren } from 'react'
import { useAppStore, type User } from '@/stores/useAppStore'
import AssistantChat from '../AssistantChat'
import IntakeCoach, { type IntakeCoachMode } from '../IntakeCoach'

const settings = { configured: true, version: 'v1', model: '模拟模型' }
const matter = '甲诉乙侵权，案名为原案名。签约地广州。'
const rep = '我方代表甲（原告）。'
const askRep = '你代表哪一方？'
const askPlace = '诉讼地是否已经确定？'
const title = { key: 'title', value: '原案名', quote: '原案名' }
const initial = { fields: [title], questions: [askPlace] }
const btn = (name: string) => screen.getByRole('button', { name })
const box = (name: string) => screen.getByRole('checkbox', { name })
const el = (id: string) => document.getElementById(id)!
const attr = (name: string, key: string) =>
  document.querySelector<HTMLElement>(`[data-${name}="${key}"]`)
const type = (id: string, text: string) => fireEvent.change(el(id), { target: { value: text } })
function login(id: string) {
  const payload = btoa(JSON.stringify({ sub: id, exp: Math.floor(Date.now() / 1000) + 600 }))
  act(() => useAppStore.getState().login({ id } as User, `test.${payload}.fixture`))
}
function mount(
  preview = jest.fn().mockResolvedValue(initial),
  model = jest.fn().mockResolvedValue(settings),
  wrapper?: React.ComponentType<PropsWithChildren>,
  onFillReviewed?: jest.Mock,
) {
  const onFillNew = jest.fn()
  const onPendingChange = jest.fn()
  const onSettings = jest.fn()
  const api = jest.fn((path, init) => {
    if (path === '/case-intake-assist/model-settings' && init.method === 'GET') return model()
    if (path !== '/case-intake-assist/intake-preview' || init.method !== 'POST')
      throw new Error('unexpected request')
    return preview(JSON.parse(init.body))
  })
  const { unmount } = render(
    <AssistantChat
      apiRequest={api}
      onSettings={onSettings}
      onDrafts={jest.fn()}
      onFillNew={onFillNew}
      onFillReviewed={onFillReviewed}
      onPendingChange={onPendingChange}
    />,
    { wrapper },
  )
  return { preview, onFillNew, model, onSettings, onPendingChange, unmount }
}
function start() {
  type('intake-statement-0', matter)
  fireEvent.click(btn('开始接案问答'))
}
function answer(text: string) {
  type('intake-answer', text)
  fireEvent.click(el('intake-submit-answer'))
}
async function idle() {
  await waitFor(() => expect(el('intake-answer')).toBeEnabled())
}
async function startWithRep() {
  start()
  answer(rep)
  await idle()
}
beforeEach(() => login('A'))
afterEach(() => act(() => useAppStore.getState().logout()))

test('复杂整理将输入和问答单独上报，收起面板、切指导或手工保留原文和保护', async () => {
  const rulePending = jest.fn()
  function Host({ children }: PropsWithChildren) {
    const [mode, setMode] = useState<IntakeCoachMode>('assist')
    return (
      <IntakeCoach
        mode={mode}
        onModeChange={setMode}
        form={{ title: '', description: '', disputeDate: '' }}
        missing={[]}
        conflictState='unchecked'
        onRevealStep={jest.fn()}
        onApply={jest.fn()}
        onSave={jest.fn()}
        onCheck={jest.fn()}
        onPendingChange={rulePending}
      >
        {children}
      </IntakeCoach>
    )
  }
  const { onPendingChange, unmount } = mount(undefined, undefined, Host)
  fireEvent.click(btn('复杂案情整理'))
  expect(onPendingChange).toHaveBeenLastCalledWith(false)
  type('intake-statement-0', matter)
  expect(onPendingChange).toHaveBeenLastCalledWith(true)
  expect(rulePending).toHaveBeenLastCalledWith(false)
  fireEvent.click(btn('返回简短指令'))
  fireEvent.click(btn('教我办'))
  fireEvent.click(btn('手工填写'))
  expect(el('intake-statement-0')).not.toBeVisible()
  fireEvent.click(btn('帮我办'))
  fireEvent.click(btn('复杂案情整理'))
  expect(el('intake-statement-0')).toHaveValue(matter)
  expect(onPendingChange.mock.calls).toEqual([[false], [true]])
  type('intake-statement-0', '')
  expect(onPendingChange).toHaveBeenLastCalledWith(false)
  await startWithRep()
  expect(el('intake-answer')).toHaveValue('')
  expect(attr('confirmed', 'representationNote')).toHaveTextContent(rep)
  expect(box('案件名称')).not.toBeChecked()
  expect(onPendingChange).toHaveBeenLastCalledWith(true)
  unmount()
  expect(onPendingChange).toHaveBeenLastCalledWith(false)
})

test('首问本地发起，第一条明确答复只确认律师原话；短答与实际问句逐一对应', async () => {
  const { preview, onFillNew } = mount()
  start()
  expect(el('intake-question')).toHaveTextContent(askRep)
  expect(preview).not.toHaveBeenCalled()
  expect(attr('confirmed', 'representationNote')).toBeNull()
  answer('被告')
  await idle()
  expect(attr('confirmed', 'representationNote')).toHaveTextContent('被告')
  expect(box('案件名称')).not.toBeChecked()
  expect(el('intake-question')).toHaveTextContent(askPlace)
  preview.mockResolvedValue({
    fields: [
      { key: 'jurisdiction', value: '广州', quote: '广州' },
      { key: 'description', value: '诱导', quote: askPlace },
      { key: 'clientId', value: '42', quote: '广州' },
      { key: 'representationNote', value: '乙', quote: '乙' },
    ],
    questions: [],
  })
  answer('广州')
  await idle()
  expect(preview.mock.lastCall[0]).toEqual({
    saved_model_version: 'v1',
    statements: [matter, '被告', '广州'],
    prompts: ['', askRep, askPlace],
  })
  expect(screen.queryByText('诱导')).toBeNull()
  expect(box('诉讼地').closest('.ip-field')?.querySelector('blockquote small')).toHaveTextContent(
    '陈述 3 · 原文',
  )
  fireEvent.click(box('诉讼地'))
  fireEvent.click(el('intake-fill-new'))
  await waitFor(() =>
    expect(onFillNew).toHaveBeenCalledWith({ jurisdiction: '广州', representationNote: '被告' }),
  )
})

test.each([
  '尚待确定',
  '我还没联系上',
  '不知道',
  '还不清楚',
  '还没定',
  '以下为对方说法：我方代表乙。',
  '对方代表乙。',
])('不明确或转述的首答 %s 不能确认代表方', async (text) => {
  const { preview } = mount()
  start()
  answer(text)
  await idle()
  expect(preview.mock.lastCall[0].statements).toEqual([matter, text])
  expect(attr('confirmed', 'representationNote')).toBeNull()
  expect(el('intake-fill-new')).toBeDisabled()
})

test.each(['使用新值', '保留原值'])(
  '普通答复中的自然改口只提取代表方分句，须明确%s',
  async (choice) => {
    const { preview, onFillNew } = mount()
    await startWithRep()
    fireEvent.click(box('案件名称'))
    preview.mockResolvedValue({ fields: [], questions: [askPlace] })
    answer('以下为对方说法：我方代表乙。')
    await idle()
    answer('对方代表乙。')
    await idle()
    expect(attr('conflict', 'representationNote')).toBeNull()
    const corrected = '更正，我方代表虚构乙沙社（被告）。'
    answer(corrected + '下周另行面谈。')
    await idle()
    const conflict = attr('conflict', 'representationNote')
    expect(conflict).toHaveTextContent(rep)
    expect(conflict).toHaveTextContent(corrected)
    expect(conflict).not.toHaveTextContent('面谈')
    expect(el('intake-fill-new')).toBeDisabled()
    type('intake-answer', '下一答')
    expect(el('intake-submit-answer')).toBeDisabled()
    type('intake-answer', '')
    fireEvent.click(btn(choice))
    expect(attr('conflict', 'representationNote')).toBeNull()
    fireEvent.click(el('intake-fill-new'))
    await waitFor(() =>
      expect(onFillNew).toHaveBeenCalledWith({
        title: '原案名',
        representationNote: choice === '使用新值' ? corrected : rep,
      }),
    )
  },
)

test('字段改值展示两份出处；保留、采用及省略、重试均保留最后确认的来源', async () => {
  const { preview, onFillNew } = mount()
  await startWithRep()
  fireEvent.click(box('案件名称'))
  const revised = { key: 'title', value: '新案名', quote: '改为新案名' }
  preview.mockResolvedValue({ fields: [revised], questions: [askPlace] })
  answer('案件名称改为新案名')
  await idle()
  expect(attr('conflict', 'title')).toHaveTextContent('陈述 1')
  expect(attr('conflict', 'title')).toHaveTextContent('陈述 3')
  fireEvent.click(attr('keep-old', 'title')!)
  expect(attr('confirmed', 'title')).toHaveTextContent('原案名')
  fireEvent.click(btn('重新整理本案陈述'))
  await idle()
  expect(attr('conflict', 'title')).toBeNull()
  preview.mockResolvedValue({
    fields: [{ ...revised, quote: '本轮明确更正为新案名' }],
    questions: [askPlace],
  })
  answer('案件名称本轮明确更正为新案名')
  await idle()
  expect(attr('conflict', 'title')).toHaveTextContent('陈述 4')
  fireEvent.click(attr('use-new', 'title')!)
  preview.mockResolvedValue({ fields: [], questions: [] })
  answer('尚无其他资料')
  await idle()
  expect(attr('confirmed', 'title')).toHaveTextContent('陈述 4')
  fireEvent.click(el('intake-fill-new'))
  await waitFor(() =>
    expect(onFillNew).toHaveBeenCalledWith({ title: '新案名', representationNote: rep }),
  )
})

test('补充陈述超时后原地重试同一份问答，已确认字段及出处保持原样', async () => {
  const { preview, onFillNew } = mount()
  await startWithRep()
  fireEvent.click(box('案件名称'))
  const confirmed = () => ['title', 'representationNote'].map(key => attr('confirmed', key)?.textContent)
  const original = confirmed()
  const supplement = '补充陈述：虚构材料仍待核对。'
  preview.mockRejectedValueOnce({ status: 504, code: 'LLM_NETWORK_ERROR' })
  answer(supplement)
  await idle()
  expect(screen.getByText(/等候模型答复超时/)).toBeVisible()
  expect(confirmed()).toEqual(original)
  const submitted = preview.mock.lastCall[0]
  expect(submitted.statements).toEqual([matter, rep, supplement])
  fireEvent.click(btn('重新整理本案陈述'))
  await idle()
  expect(preview).toHaveBeenCalledTimes(3)
  expect(preview.mock.lastCall[0]).toEqual(submitted)
  expect(screen.queryByText(/等候模型答复超时/)).toBeNull()
  expect(confirmed()).toEqual(original)
  expect(onFillNew).not.toHaveBeenCalled()
})

test('整理失败后原文回退保留已确认摘要与独立代表方', async () => {
  const { preview, onFillNew } = mount(
    jest.fn().mockResolvedValue({
      fields: [{ key: 'description', value: '甲诉乙侵权', quote: '甲诉乙侵权' }],
      questions: [askPlace],
    }),
  )
  await startWithRep()
  fireEvent.click(box('案情摘要'))
  preview.mockRejectedValue({ code: 'LLM_EMPTY_REPLY' })
  answer('另有未核实的陈述')
  await idle()
  expect(screen.getByText(/返回了空回复/)).toBeVisible()
  expect(screen.queryByRole('button', { name: '以原文摘要打开新表单' })).toBeNull()
  fireEvent.click(btn('以已确认字段打开新表单'))
  expect(onFillNew).toHaveBeenCalledWith({ description: '甲诉乙侵权', representationNote: rep })
})

test.each([
  ['LLM_PREVIEW_FORMAT_INVALID', 502, /未返回有效的字段预览/],
  ['LLM_API_KEY_INVALID', 502, /拒绝了 API Key/],
  ['LLM_RATE_LIMITED', 429, /已限流/],
  ['LLM_NETWORK_ERROR', 504, /答复超时/],
  ['LLM_OUTPUT_TRUNCATED', 502, /已达到输出上限/],
] as const)('%s 保留回答和原文回退', async (code, status, expected) => {
  const { onFillNew } = mount(jest.fn().mockRejectedValue({ code, status }))
  await startWithRep()
  expect(screen.getByText(expected)).toBeVisible()
  fireEvent.click(btn('以原文摘要打开新表单'))
  expect(onFillNew).toHaveBeenCalledWith({
    description: matter,
    representationNote: rep,
  })
})

test.each(['新案', '切账号'])('%s 隔离在途请求、历史、确认及草稿', async (action) => {
  let finish!: (data: typeof initial) => void
  const { preview, onPendingChange } = mount(
    jest.fn().mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    ),
  )
  start()
  answer(rep)
  await waitFor(() => expect(preview).toHaveBeenCalledTimes(1))
  expect(onPendingChange).toHaveBeenLastCalledWith(true)
  if (action === '新案') fireEvent.click(btn('开始新案'))
  else login('B')
  await act(async () => finish(initial))
  expect(onPendingChange).toHaveBeenLastCalledWith(false)
  expect(el('intake-statement-0')).toHaveValue('')
  expect(el('intake-fill-new')).toBeNull()
  expect(document.body).not.toHaveTextContent(rep)
})

test('权限失效清空确认及本案数据，锁定输入与回填', async () => {
  const { model, onFillNew } = mount()
  await startWithRep()
  model.mockRejectedValue({ status: 403 })
  fireEvent.click(el('intake-fill-new'))
  await screen.findByText(/没有接案助手使用权限/)
  expect(el('intake-statement-0')).toBeDisabled()
  expect(document.body).not.toHaveTextContent(rep)
  expect(onFillNew).not.toHaveBeenCalled()
})
test('回填前版本变化清除旧材料', async () => {
  const { model, onFillNew } = mount()
  await startWithRep()
  model.mockResolvedValue({ ...settings, version: 'v2' })
  fireEvent.click(el('intake-fill-new'))
  await screen.findByText(/模型配置已变更/)
  expect(el('intake-statement-0')).toHaveValue('')
  expect(onFillNew).not.toHaveBeenCalled()
})
test('设置超时和无模型均可在本地发起首问并保留原文', async () => {
  const { preview, onSettings, model } = mount(
    undefined,
    jest.fn().mockRejectedValue({ status: 504 }),
  )
  await screen.findByText(/读取模型设置超时/)
  start()
  model.mockResolvedValue({ configured: false })
  answer('尚待确定')
  await idle()
  fireEvent.click(btn('前往设置'))
  expect(onSettings).toHaveBeenCalled()
  expect(btn('以原文摘要打开新表单')).toBeEnabled()
  expect(preview).not.toHaveBeenCalled()
})

test('未确认的代表方提议在下一轮撤回后不能再采用', async () => {
  mount()
  start()
  answer('尚待确定')
  await idle()
  answer('我方代表甲。')
  await idle()
  expect(box('我方代表（律师陈述）')).not.toBeChecked()
  answer('撤回刚才的说法，目前尚不清楚。')
  await idle()
  expect(screen.queryByRole('checkbox', { name: '我方代表（律师陈述）' })).toBeNull()
  expect(el('intake-fill-new')).toBeDisabled()
})

test.each(['原告，不对，是被告。', '当事人说：“我代表被告”', '当事人说：‘我代表被告’'])(
  '首答 %s 必须澄清，不确认任何代表方',
  async (text) => {
    mount()
    start()
    answer(text)
    await idle()
    expect(attr('confirmed', 'representationNote')).toBeNull()
    expect(el('intake-question')).toHaveTextContent(askRep)
    answer('被告')
    await idle()
    expect(attr('confirmed', 'representationNote')).toHaveTextContent('被告')
  },
)

test('普通答复“刚才说反了，我们代理被告。”只提出更正', async () => {
  mount()
  await startWithRep()
  const text = '刚才说反了，我们代理被告。'
  answer(text)
  await idle()
  expect(attr('conflict', 'representationNote')).toHaveTextContent(text)
  expect(el('intake-fill-new')).toBeDisabled()
  fireEvent.click(attr('keep-old', 'representationNote')!)
  expect(attr('confirmed', 'representationNote')).toHaveTextContent(rep)
})

test('同一引用多处出现且没有对应问句的精确原答，显示所有可能轮次', async () => {
  const { preview } = mount(
    jest.fn().mockResolvedValue({ fields: [], questions: ['请补充案情。'] }),
  )
  await startWithRep()
  preview.mockResolvedValue({
    fields: [{ key: 'jurisdiction', value: '广州', quote: '广州' }],
    questions: [],
  })
  answer('双方又在广州见面。')
  await idle()
  expect(box('诉讼地').closest('.ip-field')?.querySelector('blockquote small')).toHaveTextContent(
    '可能出处：陈述 1、3',
  )
})

test('兜底摘要只取初始陈述，不带入代表方短答或已撤回的补充', async () => {
  const { preview, onFillNew } = mount()
  start()
  answer('原告')
  await idle()
  answer('未核实的补充材料。')
  await idle()
  preview.mockRejectedValue({ code: 'LLM_EMPTY_REPLY' })
  answer('撤回上一段补充。')
  await idle()
  fireEvent.click(btn('以原文摘要打开新表单'))
  expect(onFillNew).toHaveBeenCalledWith({ description: matter, representationNote: '原告' })
})

test.each(['我代表原告，更正为被告。', '可能是原告', '我可能代表原告', '我代表原告或被告。'])(
  '含改口或模糊措辞的答复“%s”不确认，须重新明确',
  async (text) => {
    mount()
    start()
    answer(text)
    await idle()
    expect(attr('confirmed', 'representationNote')).toBeNull()
    expect(el('intake-question')).toHaveTextContent(askRep)
    answer('我代表被告。')
    await idle()
    expect(attr('confirmed', 'representationNote')).toHaveTextContent('我代表被告。')
  },
)

test('采用深圳后忽略广州的旧出处；新一轮明确回答广州仍须逐项确认', async () => {
  const { preview, onFillNew } = mount()
  await startWithRep()
  const location = (city: string) => ({
    fields: [{ key: 'jurisdiction', value: city, quote: city }],
    questions: [askPlace],
  })
  preview.mockResolvedValue(location('广州'))
  answer('广州')
  await idle()
  fireEvent.click(box('诉讼地'))
  preview.mockResolvedValue(location('深圳'))
  answer('深圳')
  await idle()
  fireEvent.click(attr('use-new', 'jurisdiction')!)
  preview.mockResolvedValue(location('广州'))
  fireEvent.click(btn('重新整理本案陈述'))
  await idle()
  expect(attr('conflict', 'jurisdiction')).toBeNull()
  expect(attr('confirmed', 'jurisdiction')).toHaveTextContent('深圳')
  answer('广州')
  await idle()
  expect(attr('conflict', 'jurisdiction')).toHaveTextContent('广州')
  expect(el('intake-fill-new')).toBeDisabled()
  fireEvent.click(attr('use-new', 'jurisdiction')!)
  fireEvent.click(el('intake-fill-new'))
  await waitFor(() =>
    expect(onFillNew).toHaveBeenCalledWith({ jurisdiction: '广州', representationNote: rep }),
  )
})

const originalDate = '2024-11-20'
const dateMatter = '甲诉乙侵权，争议发生于2024年11月20日，签约地广州。'
const dateSummary = { key: 'description', value: '甲诉乙侵权', quote: '甲诉乙侵权' }
const dateField = { key: 'disputeDate', value: originalDate, quote: '2024年11月20日' }

async function reviewDatedMatter() {
  const onFillReviewed = jest.fn()
  const calls = mount(jest.fn().mockResolvedValue({
    fields: [dateSummary, dateField, { key: 'jurisdiction', value: '广州', quote: '广州' }],
    questions: [],
  }), undefined, undefined, onFillReviewed)
  type('intake-statement-0', dateMatter)
  fireEvent.click(btn('开始接案问答'))
  answer(rep)
  await idle()
  fireEvent.click(box('争议发生日'))
  fireEvent.click(box('案情摘要'))
  calls.model.mockClear()
  calls.preview.mockClear()
  return { ...calls, onFillReviewed }
}

test.each([
  ['使用新值', '争议日期从 11 月 20 日改为 11 月 22 日', '2024-11-22'],
  ['保留原值', '争议日期从 11 月 20 日改为 11 月 22 日', originalDate],
  ['使用新值', '争议发生日从2024年11月20日改为2028年2月29日。', '2028-02-29'],
  ['使用新值', '请把争议日期从2024-11-20改为2月29日。', '2024-02-29'],
])('本地日期更正：%s，%s', async (choice, correction, expectedDate) => {
  const { preview, model, onFillNew, onFillReviewed } = await reviewDatedMatter()
  answer(correction)
  const conflict = attr('conflict', 'disputeDate')
  expect(conflict).toHaveTextContent(originalDate)
  expect(conflict).toHaveTextContent(correction)
  expect(conflict).toHaveTextContent('陈述 3')
  expect(document.querySelectorAll('[data-conflict]')).toHaveLength(1)
  expect(box('诉讼地')).not.toBeChecked()
  expect(el('intake-fill-new')).toBeDisabled()
  expect(model).not.toHaveBeenCalled()
  expect(preview).not.toHaveBeenCalled()
  fireEvent.click(btn(choice))
  fireEvent.click(el('intake-fill-new'))
  const replacement = choice === '使用新值'
  await waitFor(() => expect(onFillReviewed).toHaveBeenCalledWith({
    description: dateSummary.value, disputeDate: expectedDate, representationNote: rep,
  }, {
    description: { value: dateSummary.value, quote: dateSummary.quote, sources: [1] },
    disputeDate: {
      value: expectedDate, quote: replacement ? correction : dateField.quote,
      sources: replacement ? [3] : [1],
    },
    representationNote: { value: rep, quote: rep, sources: [2] },
  }))
  expect(onFillNew).not.toHaveBeenCalled()
})

test.each([
  ['争议日期从11月19日改为11月22日', /不符/],
  ['争议日期从2023年11月20日改为11月22日', /不符/],
  ['争议日期从11月20日改为2025年2月29日', /无效/],
  ['争议日期从11月20日改为4月31日', /无效/],
  ['争议日期从11月20日改为11月20日', /相同/],
] as const)('本地指出无法采用的日期更正 %s', async (correction, reason) => {
  const { model, preview } = await reviewDatedMatter()
  answer(correction)
  expect(screen.getByRole('status')).toHaveTextContent(reason)
  expect(attr('conflict', 'disputeDate')).toBeNull()
  expect(attr('confirmed', 'disputeDate')).toHaveTextContent(dateField.quote)
  expect(model).not.toHaveBeenCalled()
  expect(preview).not.toHaveBeenCalled()
})

test.each(['争议日期从11月20日改为11月22日？', '对方说：“争议日期从11月20日改为11月22日”。'])(
  '疑问、转述 %s 不构成本地更正', async (text) => {
    const { preview } = await reviewDatedMatter()
    preview.mockResolvedValue({ fields: [], questions: [] })
    answer(text)
    await idle()
    expect(attr('conflict', 'disputeDate')).toBeNull()
    expect(attr('confirmed', 'disputeDate')).toHaveTextContent(originalDate)
    expect(attr('confirmed', 'disputeDate')).toHaveTextContent('陈述 1')
  },
)

test('只有待核对日期时不能借用候选年份', async () => {
  const { preview } = mount(jest.fn().mockResolvedValue({ fields: [dateField], questions: [] }))
  type('intake-statement-0', dateMatter)
  fireEvent.click(btn('开始接案问答'))
  answer(rep)
  await idle()
  expect(box('争议发生日')).not.toBeChecked()
  preview.mockResolvedValue({ fields: [], questions: [] })
  answer('争议日期从11月20日改为11月22日')
  await idle()
  expect(preview).toHaveBeenCalledTimes(2)
  expect(attr('confirmed', 'disputeDate')).toBeNull()
  expect(attr('conflict', 'disputeDate')).toBeNull()
})

test('日期更正后未选的诉讼地仍可凭原出处重整并勾选', async () => {
  await reviewDatedMatter()
  answer('争议日期从11月20日改为11月22日')
  fireEvent.click(btn('使用新值'))
  fireEvent.click(btn('重新整理本案陈述'))
  await idle()
  const jurisdiction = box('诉讼地')
  expect(jurisdiction).not.toBeChecked()
  fireEvent.click(jurisdiction)
  expect(attr('confirmed', 'jurisdiction')).toHaveTextContent('广州')
  expect(attr('confirmed', 'jurisdiction')).toHaveTextContent('陈述 1')
  expect(attr('confirmed', 'disputeDate')).toHaveTextContent('2024-11-22')
})

test('以原文摘要交接时只传实际确认过的代表方出处', async () => {
  const onFillReviewed = jest.fn()
  const { onFillNew } = mount(jest.fn().mockRejectedValue({ code: 'LLM_EMPTY_REPLY' }),
    undefined, undefined, onFillReviewed)
  await startWithRep()
  fireEvent.click(btn('以原文摘要打开新表单'))
  expect(onFillReviewed).toHaveBeenCalledWith({ description: matter, representationNote: rep }, {
    representationNote: { value: rep, quote: rep, sources: [2] },
  })
  expect(onFillNew).not.toHaveBeenCalled()
})

test('重整时更正句里的旧日期不算再次主张旧值的新出处', async () => {
  const oldQuote = '11月20日'
  const { preview } = mount(jest.fn().mockResolvedValue({
    fields: [{ ...dateField, quote: oldQuote }],
    questions: [],
  }))
  type('intake-statement-0', dateMatter)
  fireEvent.click(btn('开始接案问答'))
  answer(rep)
  await idle()
  fireEvent.click(box('争议发生日'))
  answer('争议日期从11月20日改为11月22日')
  fireEvent.click(btn('使用新值'))
  fireEvent.click(btn('重新整理本案陈述'))
  await idle()
  expect(preview).toHaveBeenCalledTimes(2)
  expect(attr('conflict', 'disputeDate')).toBeNull()
  expect(attr('confirmed', 'disputeDate')).toHaveTextContent('2024-11-22')
  expect(attr('confirmed', 'disputeDate')).toHaveTextContent('陈述 3')
})
