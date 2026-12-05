import { useState } from 'react'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import IntakeCoach, { type IntakeCoachProps } from '../IntakeCoach'

function setup(overrides: Partial<IntakeCoachProps> = {}) {
  const props: IntakeCoachProps = {
    mode: 'assist',
    form: { title: '', description: '', disputeDate: '' },
    missing: [],
    conflictState: 'unchecked',
    onModeChange: jest.fn(),
    onRevealStep: jest.fn(),
    onApply: jest.fn(),
    onSave: jest.fn(),
    onCheck: jest.fn(),
    onPendingChange: jest.fn(),
    ...overrides,
  }
  function page(updated: Partial<IntakeCoachProps>) {
    return (
      <>
        <IntakeCoach {...props} {...updated} />
        {['client', 'title', 'lawyer'].map((field) => (
          <input key={field} id={'intake-' + field} />
        ))}
        <button id='intake-native-conflict'>正式检测</button>
        <section id='intake-coach-receipt' tabIndex={-1}>
          当前草稿检测回执
        </section>
      </>
    )
  }
  const { rerender } = render(page({}))
  return { props, update: (changes: Partial<IntakeCoachProps>) => rerender(page(changes)) }
}

const button = (name: string) => screen.getByRole('button', { name, exact: true })
const command = () => document.getElementById('intake-coach-command')!
function send(text: string) {
  fireEvent.change(command(), { target: { value: text } })
  fireEvent.click(document.getElementById('intake-coach-send')!)
}

test.each([
  ['帮我查一下利冲', 'onCheck'],
  ['请帮我查一下利益冲突。', 'onCheck'],
  ['查利冲', 'onCheck'],
  ['先存草稿', 'onSave'],
  ['帮我先保存草稿！', 'onSave'],
  ['保存草稿', 'onSave'],
] as const)('明确指令“%s”只交给对应的原生操作一次', async (text, action) => {
  const { props } = setup()
  send(text)
  await waitFor(() => expect(command()).toHaveValue(''))
  expect(props[action]).toHaveBeenCalledTimes(1)
  expect(props[action === 'onCheck' ? 'onSave' : 'onCheck']).not.toHaveBeenCalled()
  expect(props.onApply).not.toHaveBeenCalled()
})

test.each([
  '先别存草稿',
  '不要帮我查一下利冲',
  '不用先存草稿',
  '帮我查一下利冲吗',
  '可以先存草稿吗？',
  '帮我查一下利冲？',
  '先存草稿?',
  '对方说：“先存草稿”',
  '律师让我帮我查一下利冲',
  '先存草稿，然后查利冲',
  '先存草稿。不要保存。',
])('保留待澄清的原话“%s”，零操作', (text) => {
  const { props } = setup()
  send(text)
  expect(command()).toHaveValue(text)
  expect(screen.getByRole('status')).toHaveTextContent('请明确要执行的动作')
  expect(props.onSave).not.toHaveBeenCalled()
  expect(props.onCheck).not.toHaveBeenCalled()
  expect(props.onApply).not.toHaveBeenCalled()
})

test('操作中防重复发送，失败保留指令供重试', async () => {
  let fail!: () => void
  const onCheck = jest.fn().mockImplementationOnce(
    () =>
      new Promise((_, reject) => {
        fail = reject
      }),
  )
  setup({ onCheck })
  send('帮我查一下利冲')
  expect(button('办理')).toBeDisabled()
  fireEvent.click(button('办理'))
  expect(onCheck).toHaveBeenCalledTimes(1)
  fail()
  await waitFor(() => expect(button('办理')).toBeEnabled())
  expect(command()).toHaveValue('帮我查一下利冲')
  expect(screen.getByRole('status')).toHaveTextContent('重试')
  fireEvent.click(button('办理'))
  await waitFor(() => expect(command()).toHaveValue(''))
  expect(onCheck).toHaveBeenCalledTimes(2)
})

test('空表先定位客户，后续按钮定位案名和律师，摘要可跳过', async () => {
  const { props, update } = setup({ mode: 'guide', missing: ['title', 'client', 'lawyer'] })
  fireEvent.click(button('定位到我方当事人（客户）'))
  const client = document.getElementById('intake-client')
  await waitFor(() => expect(client).toHaveFocus())
  expect(client).toHaveClass('intake-coach-highlight')
  const next = button('已完成当前项，找下一步')
  update({ missing: ['title', 'lawyer'] })
  fireEvent.click(next)
  await waitFor(() => expect(document.getElementById('intake-title')).toHaveFocus())
  update({ missing: ['lawyer'] })
  fireEvent.click(next)
  await waitFor(() => expect(document.getElementById('intake-lawyer')).toHaveFocus())
  expect(props.onRevealStep).toHaveBeenLastCalledWith(2)
  update({ missing: [] })
  expect(button('可选：补充案情摘要')).toBeVisible()
  fireEvent.click(next)
  await waitFor(() => expect(document.getElementById('intake-native-conflict')).toHaveFocus())
  expect(props.onCheck).not.toHaveBeenCalled()
})

const checklist = () => screen.getByRole('region', { name: '利冲检查下一步' })

test('缺项查利冲只调用原生校验；清单跨步骤定位，末项补齐仍可回到未发送的指令', async () => {
  const validate = jest.fn()
  const save = jest.fn()
  const apply = jest.fn()
  function NativeSteps() {
    const [step, reveal] = useState(0)
    const [missing, setMissing] = useState<IntakeCoachProps['missing']>(['client', 'lawyer'])
    const field = step === 0 ? 'client' : 'lawyer'
    return (
      <>
        <IntakeCoach
          mode='assist'
          onModeChange={jest.fn()}
          form={{ title: '', description: '', disputeDate: '' }}
          missing={missing}
          conflictState='unchecked'
          onRevealStep={reveal}
          onCheck={validate}
          onSave={save}
          onApply={apply}
        />
        <input
          key={field}
          id={'intake-' + field}
          onChange={() => setMissing((current) => current.filter((key) => key !== field))}
        />
      </>
    )
  }
  render(<NativeSteps />)
  send('查利冲')
  await waitFor(() => expect(command()).toBeEnabled())
  expect(validate).toHaveBeenCalledTimes(1)
  expect(within(checklist()).getAllByRole('button')).toHaveLength(2)
  fireEvent.change(command(), { target: { value: '待补充的案情' } })
  for (const [key, label] of [
    ['client', '我方当事人（客户）'],
    ['lawyer', '负责律师'],
  ]) {
    fireEvent.click(within(checklist()).getByRole('button', { name: label }))
    await waitFor(() => expect(document.getElementById('intake-' + key)).toHaveFocus())
    const native = document.getElementById('intake-' + key)!
    expect(native).toHaveClass('intake-coach-highlight')
    fireEvent.change(native, { target: { value: '合成资料' } })
    expect(within(checklist()).queryByRole('button', { name: label })).toBeNull()
    fireEvent.click(button('返回对话'))
    expect(command()).toHaveFocus()
    expect(command()).toHaveValue('待补充的案情')
  }
  expect(checklist()).toHaveTextContent('必填信息已齐备')
  expect(validate).toHaveBeenCalledTimes(1)
  expect(save).not.toHaveBeenCalled()
  expect(apply).not.toHaveBeenCalled()
})

test('一键查看与收起待补项保留在办问答和未提交的代表方答复', () => {
  const { props } = setup({ missing: ['client'] })
  send('甲诉乙游戏侵权')
  fireEvent.change(command(), { target: { value: '我代表被告' } })
  fireEvent.click(button('查看待补项'))
  expect(button('收起待补项')).toHaveAttribute('aria-expanded', 'true')
  expect(checklist()).toBeVisible()
  fireEvent.click(button('收起待补项'))
  expect(screen.queryByRole('region', { name: '利冲检查下一步' })).toBeNull()
  expect(command()).toHaveValue('我代表被告')
  expect(command()).toHaveAccessibleName('你代表哪一方？')
  expect(props.onPendingChange).toHaveBeenLastCalledWith(true)
  expect(props.onApply).not.toHaveBeenCalled()
  expect(props.onCheck).not.toHaveBeenCalled()
  expect(props.onSave).not.toHaveBeenCalled()
})

test.each(['还差什么？', '还差什么', '还缺什么？', '下一步', '下一步怎么做？'])(
  '“%s”只读展示实时清单，字段齐备不启动检查',
  (text) => {
    const { props, update } = setup({ missing: ['client'] })
    send(text)
    expect(within(checklist()).getByRole('button', { name: '我方当事人（客户）' })).toBeVisible()
    update({ missing: [], conflictState: 'stale' })
    expect(checklist()).toHaveTextContent('必填信息已齐备')
    expect(checklist()).toHaveTextContent('检测结果已过期')
    expect(within(checklist()).queryByRole('button')).toBeNull()
    expect(props.onRevealStep).not.toHaveBeenCalled()
    expect(props.onCheck).not.toHaveBeenCalled()
    expect(props.onSave).not.toHaveBeenCalled()
    expect(props.onApply).not.toHaveBeenCalled()
  },
)

test.each([
  ['checked', '已有检测回执'],
  ['limited', '覆盖受限'],
  ['review', '需要复核'],
] as const)('“下一步”在 %s 时优先引导看回执，定位不运行检测', async (state, message) => {
  const { props } = setup({ conflictState: state })
  send('下一步')
  expect(checklist().querySelector('p')).toHaveTextContent(message)
  fireEvent.click(button('查看检测回执'))
  await waitFor(() => expect(document.getElementById('intake-coach-receipt')).toHaveFocus())
  fireEvent.click(button('返回对话'))
  expect(command()).toHaveFocus()
  expect(props.onRevealStep).not.toHaveBeenCalled()
  expect(props.onCheck).not.toHaveBeenCalled()
  expect(props.onSave).not.toHaveBeenCalled()
})

test('版本冲突优先提示重新打开，查利冲不提交旧草稿', () => {
  const { props, update } = setup({ conflictState: 'checked' })
  send('下一步')
  expect(button('查看检测回执')).toBeVisible()
  update({ reopenRequired: true, missing: ['lawyer'] })
  expect(checklist()).toHaveTextContent('重新打开最新草稿')
  expect(within(checklist()).queryByRole('button')).toBeNull()
  send('查利冲')
  expect(checklist()).toHaveTextContent('重新打开最新草稿')
  expect(props.onCheck).not.toHaveBeenCalled()
  expect(props.onSave).not.toHaveBeenCalled()
})

test.each([
  ['stale', '当前输入已变化'],
  ['limited', '本次检查覆盖受限'],
  ['review', '复核要求'],
] as const)('检查状态 %s 提示处理并保留核对入口', (state, expected) => {
  setup({ mode: 'guide', conflictState: state })
  expect(screen.getByText(new RegExp(expected))).toBeVisible()
  expect(button('定位到利益冲突检查')).toBeVisible()
  expect(screen.queryByText('定位到保存草稿')).toBeNull()
})

test('简短案情先问代表方，转述需澄清，只填已勾选且能追溯原话的字段', () => {
  const { props } = setup()
  const matter = '甲诉乙游戏侵权'
  send(matter)
  expect(screen.getByRole('textbox', { name: '你代表哪一方？' })).toBeVisible()
  expect(props.onPendingChange).toHaveBeenLastCalledWith(true)
  send('当事人说：“我代表被告”')
  expect(props.onApply).not.toHaveBeenCalled()
  expect(screen.getByRole('status')).toHaveTextContent('明确回答')
  send('我代表原告')
  expect(button('填入已核对字段')).toBeDisabled()
  expect(screen.getAllByRole('checkbox')).toHaveLength(3)
  expect(screen.getByText('原文 我代表原告')).toBeVisible()
  expect(screen.getAllByText('原文 ' + matter)).toHaveLength(2)
  fireEvent.click(screen.getByRole('checkbox', { name: '案情摘要' }))
  fireEvent.click(screen.getByRole('checkbox', { name: '我方代表（律师陈述）' }))
  fireEvent.click(button('填入已核对字段'))
  expect(props.onApply).toHaveBeenCalledWith({
    description: matter,
    representationNote: '我代表原告',
  })
  expect(screen.getByRole('status')).toHaveTextContent(
    '已填入当前表单的案情摘要、我方代表（律师陈述），请核对。',
  )
  expect(screen.getByRole('status')).not.toHaveTextContent('案件名称')
  expect(props.onPendingChange).toHaveBeenLastCalledWith(false)
})

test('尚待确定不产生代表方候选', () => {
  setup()
  send('甲诉乙游戏侵权')
  send('尚待确定')
  expect(screen.getAllByRole('checkbox')).toHaveLength(2)
  expect(screen.queryByRole('checkbox', { name: /我方代表/ })).toBeNull()
})

test('自然改口即时比较原新值，可以保留；手工填写变化后须再次核对', () => {
  const { props, update } = setup({
    form: { title: '', disputeDate: '', description: '', representationNote: '我代表原告' },
  })
  const correction = '刚才说反了，我们代理被告。'
  send(correction)
  expect(screen.getByText('原值 我代表原告')).toBeVisible()
  expect(screen.getByText('新值 ' + correction)).toBeVisible()
  fireEvent.click(button('保留原值'))
  expect(props.onApply).not.toHaveBeenCalled()
  send(correction)
  update({ form: { ...props.form, representationNote: '手工核对的值' } })
  fireEvent.click(button('使用新值'))
  expect(props.onApply).not.toHaveBeenCalled()
  expect(screen.getByText('原值 手工核对的值')).toBeVisible()
  fireEvent.click(button('使用新值'))
  expect(props.onApply).toHaveBeenCalledWith({ representationNote: correction })
})

test.each([
  ['案名改为游戏侵权争议', 'title', '游戏侵权争议'],
  ['摘要：当事人反映游戏素材被使用', 'description', '当事人反映游戏素材被使用'],
  ['争议发生日：2024年2月29日', 'disputeDate', '2024-02-29'],
])('字段命令核对后才回填：%s', (text, key, value) => {
  const { props } = setup()
  send(text)
  expect(props.onApply).not.toHaveBeenCalled()
  expect(screen.getByText('原文 ' + text)).toBeVisible()
  fireEvent.click(button('使用新值'))
  expect(props.onApply).toHaveBeenCalledWith({ [key]: value })
})

test('无效日期保留原话且不可应用', () => {
  setup()
  send('争议日期：2025年2月29日')
  expect(command()).toHaveValue('争议日期：2025年2月29日')
  expect(screen.queryByRole('button', { name: '使用新值' })).toBeNull()
})

test('切换手工、教练与复杂整理保留已有输入', () => {
  const { props, update } = setup({ children: <textarea aria-label='复杂案情原文' /> })
  fireEvent.change(command(), { target: { value: '未提交' } })
  expect(props.onPendingChange).toHaveBeenLastCalledWith(true)
  fireEvent.click(button('复杂案情整理'))
  const note = screen.getByRole('textbox', { name: '复杂案情原文' })
  fireEvent.change(note, { target: { value: '复杂案情片段' } })
  for (const mode of ['guide', 'manual'] as const) {
    update({ mode })
    expect(note).not.toBeVisible()
    expect(props.onPendingChange).toHaveBeenLastCalledWith(true)
  }
  update({ mode: 'assist' })
  expect(note).toBeVisible()
  expect(note).toHaveValue('复杂案情片段')
  fireEvent.click(button('返回简短指令'))
  expect(command()).toHaveValue('未提交')
  fireEvent.change(command(), { target: { value: '' } })
  expect(props.onPendingChange).toHaveBeenLastCalledWith(false)
})

test('询问上次结果只定位回执，缺少回执时也不发起检测', async () => {
  const { props, update } = setup()
  send('上次利冲结果是什么？')
  expect(screen.getByRole('status')).toHaveTextContent('没有可查看的检测回执')
  update({ conflictState: 'limited' })
  send('查看检测回执')
  await waitFor(() => expect(document.getElementById('intake-coach-receipt')).toHaveFocus())
  expect(props.onCheck).not.toHaveBeenCalled()
  expect(props.onSave).not.toHaveBeenCalled()
})
