import { useEffect, useRef, useState, type ReactNode } from 'react'
import type { ConflictCheckRequiredField, IntakeFormState } from '../batch01/Batch01Prototype'
import type { IntakePrefill } from './intakeHandoff'
import { representationQuote } from './AssistantChat'
import SavedConflictReceipt from './SavedConflictReceipt'
import './IntakeCoach.css'

export type IntakeCoachMode = 'guide' | 'assist' | 'manual'
export type IntakeCoachProps = {
  mode: IntakeCoachMode
  onModeChange: (mode: IntakeCoachMode) => void
  form: Pick<IntakeFormState, 'title' | 'description' | 'disputeDate' | 'representationNote'> &
    Partial<Pick<IntakeFormState, 'intakeId' | 'intakeCode' | 'revision' | 'clientName' | 'opponentName' | 'opponentAliases'>>
  relatedNames?: string[]
  reviewVersion?: number
  isCurrentDraft?: () => boolean
  reuseSaved?: boolean
  onAnswerText?: (key: 'title' | 'opponentName', value: string) => void
  missing: readonly ConflictCheckRequiredField[]
  conflictState: 'unchecked' | 'stale' | 'checked' | 'review' | 'limited'
  hasSavedReceipt?: boolean
  reopenRequired?: boolean
  onRevealStep: (step: number) => void
  onApply: (fields: IntakePrefill) => void
  onSave: () => unknown
  onCheck: () => unknown
  reviewReceipt?: { refresh: () => Promise<string>; apiRequest: (path: string) => Promise<any> }
  recheck?: { taskId: string; apiRequest: (path: string) => Promise<any>; run: () => unknown }
  onPendingChange?: (pending: boolean) => void
  busy?: boolean
  children?: ReactNode
}

type Target = { step: number; id: string; label: string; instruction: string }
const targets: Record<ConflictCheckRequiredField | 'description', Target> = {
  title: {
    step: 0,
    id: 'intake-title',
    label: '案件名称',
    instruction: '在“案件名称”输入便于辨认的短名称，例如当事人名称和争议事项。',
  },
  description: {
    step: 0,
    id: 'intake-description',
    label: '案情摘要',
    instruction: '在“案情摘要”写明谁与谁发生什么争议，以及当事人的诉求。',
  },
  client: {
    step: 0,
    id: 'intake-client',
    label: '我方当事人（客户）',
    instruction: '在“我方当事人（客户）”搜索名称，核对身份后选择对应的客户档案。',
  },
  opponentName: {
    step: 0,
    id: 'intake-opponent',
    label: '对方当事人',
    instruction: '在“对方当事人”的法定名称或证件姓名栏输入经核实的全称。',
  },
  opponentIdentityNumber: {
    step: 0,
    id: 'intake-opponent-identity-number',
    label: '对方身份标识',
    instruction: '在对方身份标识栏选择标识类型，并按证件填写对应号码。',
  },
  caseType: {
    step: 0,
    id: 'intake-case-type',
    label: '案件类型',
    instruction: '打开“案件类型”下拉框，选择本案实际类型。',
  },
  businessArea: {
    step: 0,
    id: 'intake-business-area',
    label: '业务领域',
    instruction: '打开“业务领域”下拉框，选择本案所属领域。',
  },
  subArea: {
    step: 0,
    id: 'intake-sub-area',
    label: '子领域',
    instruction: '在“子领域”中选择与本案事项相符的分类。',
  },
  lawyer: {
    step: 2,
    id: 'intake-lawyer',
    label: '负责律师',
    instruction: '在“团队与费用”的负责律师栏搜索姓名并选择承办律师。',
  },
}

function nextTarget({ missing, conflictState, hasSavedReceipt }: IntakeCoachProps): Target {
  if (hasSavedReceipt && !missing.length) return {
    step: 1, id: 'intake-coach-saved-receipt', label: '上次检测回执',
    instruction: '打开上次检测回执，核对当时的检索范围和人工复核要求。',
  }
  if (missing.includes('client')) return targets.client
  if (missing.includes('title')) return targets.title
  if (missing.length) return targets[missing[0]]
  if (conflictState === 'checked')
    return {
      step: 1,
      id: 'intake-native-save',
      label: '保存草稿',
      instruction: '核对原生表单中的检测结果和当前填写内容，需要保存时点击“保存草稿”。',
    }
  return {
    step: 1,
    id: 'intake-native-conflict',
    label: '利益冲突检查',
    instruction:
      conflictState === 'limited'
        ? '本次检查覆盖受限。请核对原生结果中的检索范围，补齐资料并处理未覆盖事项。'
        : conflictState === 'review'
          ? '在“利益冲突检查”查看命中明细及复核要求，按页面提示进入复核。'
          : conflictState === 'stale'
            ? '当前输入已变化。核对当事人后，点击“保存最新输入并检测”。'
            : '在“利益冲突检查”核对当事人，点击原生检测按钮，并查看返回结果。',
  }
}

const fieldNames = {
  title: '案件名称',
  description: '案情摘要',
  disputeDate: '争议发生日',
  representationNote: '我方代表（律师陈述）',
} as const
type Key = keyof typeof fieldNames
type Candidate = { key: Key; value: string; source: string; previous: string }
const fieldCommands: Record<string, Key> = {
  案名: 'title',
  案件名称: 'title',
  摘要: 'description',
  案情摘要: 'description',
  争议日期: 'disputeDate',
  争议发生日: 'disputeDate',
  争议发生日期: 'disputeDate',
}

const receiptGuidance = {
  checked: '已有检测回执，请查看检测结果和处置要求。',
  review: '本次检测需要复核，请查看回执中的命中明细和复核要求。',
  limited: '本次检查覆盖受限，请查看回执，人工核实未覆盖的事项。',
}

const questions: Record<ConflictCheckRequiredField, string> = {
  title: '案件名称是什么？',
  client: '我方当事人对应哪个客户档案？',
  opponentName: '对方当事人的全称是什么？',
  opponentIdentityNumber: '请在原生表单核对并填写对方身份标识。',
  lawyer: '由哪位律师负责？',
  caseType: '这个案件属于哪种类型？',
  businessArea: '本案属于哪个业务领域？',
  subArea: '具体属于哪个子领域？',
}

function nativeDate(raw: string) {
  const m =
    /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(raw) ?? /^(\d{4})年(\d{1,2})月(\d{1,2})日$/.exec(raw)
  if (!m || m[1] === '0000') return ''
  const iso = m[1] + '-' + m[2].padStart(2, '0') + '-' + m[3].padStart(2, '0')
  const date = new Date(iso + 'T00:00:00Z')
  return !isNaN(date.getTime()) && date.toISOString().slice(0, 10) === iso ? iso : ''
}

export default function IntakeCoach(props: IntakeCoachProps) {
  const { mode, onModeChange, form, busy, children } = props
  const target = nextTarget(props)
  const [input, setInput] = useState('')
  const [matter, setMatter] = useState('')
  const [candidates, setCandidates] = useState<Candidate[]>([])
  const [checked, setChecked] = useState<Key[]>([])
  const [notice, setNotice] = useState('')
  const [advanced, setAdvanced] = useState(false)
  const [opened, setOpened] = useState(false)
  const [located, setLocated] = useState<IntakeCoachMode | null>(null)
  const [showChecklist, setShowChecklist] = useState(false)
  const [checking, setChecking] = useState<false | 'check' | 'recheck'>(false)
  const [reviewBinding, setReviewBinding] = useState<{
    intakeId: string; revision?: string; taskId?: string; isCurrent?: () => boolean
  }>()
  const reviewAttempt = useRef(0)
  const canReview = Boolean(props.reviewReceipt)
  useEffect(() => {
    setReviewBinding(undefined)
    return () => { reviewAttempt.current++ }
  }, [canReview, mode, form.intakeId, form.revision, busy, advanced])
  const checkDraft = useRef(props.isCurrentDraft)
  const checkHeading = useRef<HTMLHeadingElement>(null)
  const field = props.missing[0]
  const commandBox = useRef<HTMLTextAreaElement>(null)
  const receipt =
    props.conflictState === 'unchecked' || props.conflictState === 'stale'
      ? ''
      : receiptGuidance[props.conflictState]
  const [acting, setActing] = useState(false)
  const running = useRef(false)
  const mounted = useRef(true)
  const highlighted = useRef<HTMLElement | null>(null)
  const frame = useRef(0)
  const timer = useRef(0)
  const blocked = !!busy || acting
  const commandPending = Boolean(input.trim() || matter || candidates.length)
  const pending = commandPending || !!checking
  const repeatAvailable = !!props.recheck
  useEffect(() => {
    if (checking === 'recheck' && !repeatAvailable) setChecking(false)
  }, [checking, repeatAvailable])
  useEffect(() => {
    setChecking(false)
  }, [mode, busy, props.reopenRequired, form.intakeId, form.revision])
  const pendingChange = useRef(props.onPendingChange)
  pendingChange.current = props.onPendingChange
  useEffect(() => {
    pendingChange.current?.(pending)
  }, [pending])
  useEffect(() => () => pendingChange.current?.(false), [])
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      window.cancelAnimationFrame(frame.current)
      window.clearTimeout(timer.current)
      highlighted.current?.classList.remove('intake-coach-highlight')
    }
  }, [])

  function locate(item: Pick<Target, 'id' | 'label'> & { step?: number } = target) {
    if (item.step !== undefined) props.onRevealStep(item.step)
    window.cancelAnimationFrame(frame.current)
    window.clearTimeout(timer.current)
    highlighted.current?.classList.remove('intake-coach-highlight')
    frame.current = window.requestAnimationFrame(() => {
      const control = document.getElementById(item.id)
      if (!control) {
        setNotice('请在原生表单中打开相应步骤，找到“' + item.label + '”。')
        return
      }
      setLocated(mode)
      const visible = control.closest<HTMLElement>('.ant-select') ?? control
      highlighted.current = visible
      visible.classList.add('intake-coach-highlight')
      visible.scrollIntoView?.({ block: 'center', behavior: 'auto' })
      control.focus({ preventScroll: true })
      timer.current = window.setTimeout(
        () => visible.classList.remove('intake-coach-highlight'),
        3000,
      )
    })
  }

  function returnToCommand() {
    highlighted.current?.classList.remove('intake-coach-highlight')
    setLocated(null)
    commandBox.current?.scrollIntoView?.({ block: 'center' })
    commandBox.current?.focus({ preventScroll: true })
  }

  function candidate(key: Key, value: string, source: string): Candidate {
    return { key, value, source, previous: form[key] ?? '' }
  }
  function propose(items: Candidate[]) {
    setCandidates(items)
    setChecked([])
    setMatter('')
    setInput('')
    setNotice('')
  }
  function apply(keys: Key[]) {
    if (blocked || !keys.length) return
    if (candidates.some((c) => (form[c.key] ?? '') !== c.previous)) {
      setCandidates(candidates.map((c) => candidate(c.key, c.value, c.source)))
      setChecked([])
      setNotice('原生表单的值已变化，请重新核对当前值与候选。')
      return
    }
    const chosen = candidates.filter((c) => keys.includes(c.key))
    if (!chosen.length) return
    props.onApply(Object.fromEntries(chosen.map((c) => [c.key, c.value])))
    setCandidates([])
    setChecked([])
    setNotice(
      '已填入当前表单的' + chosen.map((field) => fieldNames[field.key]).join('、') + '，请核对。',
    )
  }

  async function execute(kind: 'save' | 'check' | 'recheck') {
    if (blocked || running.current) return
    running.current = true
    setActing(true)
    try {
      if (kind === 'recheck') await props.recheck?.run()
      else if (kind === 'check') await props.onCheck()
      else await props.onSave()
      if (mounted.current) {
        setInput('')
        if (kind === 'save') setNotice('已请求原生保存，请查看表单中的保存结果。')
        else
          setNotice(
            props.missing.length ? '' : '已请求原生利益冲突检查，请查看表单中的结果或缺项提示。',
          )
      }
    } catch {
      if (mounted.current) setNotice('操作未完成，请核对原生表单提示后重试。')
    } finally {
      running.current = false
      if (mounted.current) setActing(false)
    }
  }

  function confirmCheck() {
    if (!checking || blocked || running.current || props.reopenRequired || props.missing.length) return
    if (checkDraft.current?.() === false || (checking === 'recheck' && !props.recheck)) return setChecking(false)
    pendingChange.current?.(commandPending)
    setChecking(false)
    void execute(checking)
  }

  function send() {
    const raw = input.trim()
    if (!raw || blocked || running.current || candidates.length) return
    const command = raw.replace(/[。！!]$/u, '')
    const attempt = ++reviewAttempt.current
    setReviewBinding(undefined)
    if (/^(?:请帮我|帮我|请)?处理这次利冲复核$/.test(command) && !matter) {
      setInput('')
      setShowChecklist(false)
      const intakeId = form.intakeId
      const isCurrent = props.isCurrentDraft
      if (props.reviewReceipt && intakeId && !props.reopenRequired && isCurrent?.() !== false) {
        const binding = { intakeId, revision: form.revision, isCurrent }
        setReviewBinding(binding)
        setNotice('')
        const stillCurrent = () => mounted.current && attempt === reviewAttempt.current && isCurrent?.() !== false
        void props.reviewReceipt.refresh().then(taskId => {
          if (!stillCurrent()) return
          setReviewBinding({ ...binding, taskId })
          setNotice('')
        }).catch(() => {
          if (!stillCurrent()) return
          setReviewBinding(undefined)
          setNotice('无法核实当前草稿的回执，请重新打开草稿或重试复核指令。')
        })
      } else setNotice('请打开当前未修改的服务端草稿，再处理这次复核。')
      return
    }
    if (/^(?:还[差缺]什么|下一步(?:怎么做)?)[？?]?$/.test(command)) {
      setShowChecklist(true)
      setInput('')
      setNotice('')
      return
    }
    if (/^(?:查看(?:上次)?(?:利冲|检测)回执|上次(?:利冲|检测)结果(?:是什么|呢)?)[？?]?$/.test(command)) {
      setInput('')
      if (props.reopenRequired) {
        setNotice('请重新打开最新草稿，再查看检测回执。')
      } else if (receipt) {
        setNotice('已定位到本次检测回执。')
        locate({ id: 'intake-coach-receipt', label: '检测回执' })
      } else if (props.hasSavedReceipt) {
        setNotice('点击“查看上次检测回执”，读取当时的结果。')
        locate({ id: 'intake-coach-saved-receipt', label: '上次检测回执' })
      } else {
        setNotice('当前表单没有可查看的检测回执。')
      }
      return
    }
    if (matter) {
      const note = representationQuote(raw, true, matter)
      if (!note && command !== '尚待确定') {
        setNotice('请用一句话明确回答，例如“我代表被告”，或回答“尚待确定”。')
        return
      }
      const items = [candidate('description', matter, matter)]
      if (matter.length <= 60 && !/[，,。！？；;\n]/.test(matter))
        items.unshift(candidate('title', matter, matter))
      if (note) items.push(candidate('representationNote', note, raw))
      propose(items)
      return
    }
    const repeat = /^(?:请|帮我|请帮我)?再查(?:一次|一下)?(?:利冲|冲突|利益冲突)$/.test(command)
    if (repeat ||
      /^(?:请|帮我|请帮我)?(?:查(?:一下)?(?:利冲|冲突|利益冲突)|运行利益冲突检查|进行利益冲突检查|检查利益冲突)$/.test(
        command,
      )
    ) {
      setInput('')
      setNotice('')
      setLocated(null)
      setShowChecklist(!!props.reopenRequired)
      checkDraft.current = props.isCurrentDraft
      if (repeat && !props.recheck) {
        setNotice('请打开已检测且未修改的草稿后再查。资料有改动时，请用“查利冲”重新核对。')
      } else if (!props.reopenRequired) setChecking(repeat ? 'recheck' : 'check')
      return
    }
    if (/^(?:请|帮我|请帮我)?(?:保存(?:草稿)?|先(?:存|保存)草稿)$/.test(command)) {
      void execute('save')
      return
    }
    if (representationQuote(raw, false, '') === raw) {
      propose([candidate('representationNote', raw, raw)])
      return
    }
    const edit =
      /^(?:请|帮我|请帮我)?(?:把|将)?(案件名称|案名|案情摘要|摘要|争议发生日期|争议发生日|争议日期)\s*(?:更正为|更新为|改为|改成|设为|定为|填为|是|[：:])\s*(.+)$/s.exec(
        command,
      )
    if (edit) {
      const key = fieldCommands[edit[1]]
      const value = key === 'disputeDate' ? nativeDate(edit[2].trim()) : edit[2].trim()
      if (!value) {
        setNotice('请填写有效的争议发生日，例如“争议发生日：2026-12-04”。')
        return
      }
      propose([candidate(key, value, raw)])
      return
    }
    if (
      /(?:诉|争议|纠纷|侵权|合同|委托)/.test(raw) &&
      !/[“”「」"'？?]|不要|不用|不能|别(?:查|存)|(?:说|称|表示)[：:]/.test(raw)
    ) {
      setMatter(raw)
      setInput('')
      setNotice('')
      return
    }
    setNotice(
      children
        ? '请明确要执行的动作，或使用“复杂案情整理”逐项核对。'
        : '请明确要执行的动作，例如“帮我查一下利冲”或“先存草稿”。',
    )
  }

  return (
    <section id='intake-coach' className='intake-coach' aria-label='接案办理助手'>
      <nav aria-label='办理方式'>
        {(
          [
            ['guide', '教我办'],
            ['assist', '帮我办'],
            ['manual', '手工填写'],
          ] as const
        ).map(([value, label]) => (
          <button
            type='button'
            key={value}
            id={'intake-coach-' + value}
            aria-pressed={mode === value}
            onClick={() => {
              onModeChange(value)
              setNotice('')
            }}
          >
            {label}
          </button>
        ))}
      </nav>
      {mode === 'guide' && (
        <div className='ic-body'>
          <h2>{target.label}</h2>
          <p>{target.instruction}</p>
          <button type='button' id='intake-coach-locate' onClick={() => locate()}>
            定位到{target.label}
          </button>
          {!props.missing.includes('client') &&
            !props.missing.includes('title') &&
            !form.description.trim() && (
              <button type='button' onClick={() => locate(targets.description)}>
                可选：补充案情摘要
              </button>
            )}
          {located === 'guide' && (
            <button
              type='button'
              id='intake-coach-next'
              className='ic-next'
              onClick={() => locate()}
            >
              已完成当前项，找下一步
            </button>
          )}
        </div>
      )}
      <div className='ic-body' hidden={mode !== 'assist'}>
        {reviewBinding && reviewBinding.intakeId === form.intakeId && reviewBinding.revision === form.revision &&
          reviewBinding.isCurrent?.() !== false && props.reviewReceipt &&
          !busy && !props.reopenRequired && !advanced && !commandPending && (!reviewBinding.taskId ?
          <p role='status'>正在核对服务端草稿的当前回执…</p> :
          <SavedConflictReceipt intakeId={reviewBinding.intakeId} taskId={reviewBinding.taskId}
            apiRequest={props.reviewReceipt.apiRequest} autoOpen forReview>
            <a href={'/conflict?' + new URLSearchParams({ task_id: reviewBinding.taskId, intake_id: reviewBinding.intakeId, focus: 'review' })}
              onClick={event => { if (reviewBinding.isCurrent?.() === false) event.preventDefault() }}>
              进入本次原生复核
            </a>
          </SavedConflictReceipt>
        )}
        {checking && !busy && !props.reopenRequired && (
          <section className='ic-review' aria-label={field ? '补充利冲资料' : '核对本次利冲检查'}>
            <h3 ref={checkHeading} tabIndex={-1} aria-live='polite'>{field ? questions[field] : '核对本次利冲检查'}</h3>
            {field ? (
              <>
                {(field === 'title' || field === 'opponentName') && props.onAnswerText ? (
                  <form key={field} onSubmit={event => {
                    event.preventDefault()
                    const value = String(new FormData(event.currentTarget).get('answer') ?? '').trim()
                    if (checkDraft.current?.() === false) return setChecking(false)
                    if (value && !blocked) props.onAnswerText?.(field, value)
                  }}>
                    <input name='answer' aria-label={questions[field]} required />
                    <button type='submit' disabled={blocked}>填入并继续</button>
                  </form>
                ) : <p>{targets[field].instruction}</p>}
                <button type='button' disabled={blocked} onClick={() => locate(targets[field])}>
                  定位到{targets[field].label}
                </button>
              </>
            ) : (
              <div key={props.reviewVersion}>
                <p>当前草稿：{form.intakeCode || form.intakeId || '尚未保存'}　案名：{form.title}</p>
                <p>我方客户：{form.clientName}　对方当事人：{form.opponentName}</p>
                {form.opponentAliases && <p>对方别名：{form.opponentAliases}</p>}
                <p>关联方：{props.relatedNames?.join('、') || '未登记'}</p>
                <p>争议发生日：{form.disputeDate || '未填写'}　我方代表：{form.representationNote || '未填写'}</p>
                {checking === 'recheck' ? props.recheck && form.intakeId && (
                  <>
                    <p>请核对上次检测回执。再次检测使用当前草稿版本：{form.revision}</p>
                    <SavedConflictReceipt intakeId={form.intakeId} taskId={props.recheck.taskId}
                      apiRequest={props.recheck.apiRequest} autoOpen>
                      <button type='button' disabled={blocked} onClick={confirmCheck}>确认并再次查利冲</button>
                    </SavedConflictReceipt>
                  </>
                ) : <>
                  <p>{props.reuseSaved ? '使用已保存的当前草稿' : '将先保存当前表单'}，再确认当事人事实并运行利益冲突检查。</p>
                  <button type='button' disabled={blocked} onClick={confirmCheck}>确认并查利冲</button>
                </>}
              </div>
            )}
            {located === 'assist' && <button type='button' className='ic-next' onClick={() => {
              setLocated(null)
              checkHeading.current?.focus()
            }}>返回对话</button>}
            <button type='button' onClick={() => {
              setChecking(false)
              setLocated(null)
            }}>取消本次利冲检查</button>
          </section>
        )}
        {!advanced && !checking && (
          <>
            <form
              onSubmit={(e) => {
                e.preventDefault()
                send()
              }}
            >
              <label htmlFor='intake-coach-command'>
                {matter ? '你代表哪一方？' : '你希望我帮你办什么？'}
              </label>
              {matter && <blockquote>{matter}</blockquote>}
              <textarea
                id='intake-coach-command'
                ref={commandBox}
                rows={2}
                value={input}
                disabled={blocked}
                readOnly={!!candidates.length}
                onChange={(e) => setInput(e.target.value)}
                placeholder={
                  matter
                    ? '写明当事人名称、原告或被告，或答“尚待确定”。'
                    : '可输入案情、问“还差什么？”，或说“查利冲”“保存草稿”。'
                }
              />
              <button
                type='submit'
                id='intake-coach-send'
                disabled={blocked || !input.trim() || !!candidates.length}
              >
                {matter ? '提交代表方答复' : '办理'}
              </button>
              <button
                type='button'
                id='intake-coach-toggle-missing'
                aria-expanded={showChecklist}
                aria-controls='intake-coach-missing'
                onClick={() => setShowChecklist(!showChecklist)}
              >
                {showChecklist ? '收起待补项' : '查看待补项'}
              </button>
              {matter && (
                <button
                  type='button'
                  onClick={() => {
                    setMatter('')
                    setInput('')
                    setNotice('')
                  }}
                >
                  取消本次问答
                </button>
              )}
            </form>
            {showChecklist && (
              <section
                id='intake-coach-missing'
                className='ic-checklist'
                aria-label='利冲检查下一步'
              >
                {props.reopenRequired ? (
                  <p role='status' id={notice ? undefined : 'intake-coach-status'}>
                    草稿版本已变化，请重新打开最新草稿，核对后再继续办理。
                  </p>
                ) : (
                  <>
                    {props.hasSavedReceipt && (
                      <button type='button' onClick={() => locate({ id: 'intake-coach-saved-receipt', label: '上次检测回执' })}>
                        定位到上次检测回执
                      </button>
                    )}
                    {receipt && (
                      <>
                        <p>{receipt}</p>
                        <button
                          type='button'
                          id='intake-coach-view-receipt'
                          onClick={() => locate({ id: 'intake-coach-receipt', label: '检测回执' })}
                        >
                          查看检测回执
                        </button>
                      </>
                    )}
                    <p role='status' id={notice ? undefined : 'intake-coach-status'}>
                      {props.missing.length
                        ? '还有 ' + props.missing.length + ' 项必填信息待补，点击字段即可填写。'
                        : '当前表单的必填信息已齐备。'}
                    </p>
                    {props.conflictState === 'stale' && (
                      <p>原检测结果已过期，请核对最新输入后再发起检查。</p>
                    )}
                    {props.missing.length > 0 && (
                      <ul>
                        {props.missing.map((key) => (
                          <li key={key}>
                            <button
                              type='button'
                              data-coach-missing={key}
                              disabled={blocked}
                              onClick={() => locate(targets[key])}
                            >
                              {targets[key].label}
                            </button>
                          </li>
                        ))}
                      </ul>
                    )}
                  </>
                )}
                {located === 'assist' && (
                  <button
                    type='button'
                    className='ic-next'
                    id='intake-coach-return'
                    disabled={blocked}
                    onClick={returnToCommand}
                  >
                    返回对话
                  </button>
                )}
              </section>
            )}
            {candidates.length > 0 && (
              <section className='ic-review' aria-label='核对原值和候选'>
                <h3>{candidates.length === 1 ? '核对本次修改' : '勾选已核对的字段'}</h3>
                {candidates.map((c) => (
                  <div key={c.key} data-coach-field={c.key}>
                    <label>
                      {candidates.length > 1 && (
                        <input
                          type='checkbox'
                          checked={checked.includes(c.key)}
                          disabled={blocked}
                          onChange={(e) =>
                            setChecked(
                              e.target.checked
                                ? [...checked, c.key]
                                : checked.filter((k) => k !== c.key),
                            )
                          }
                        />
                      )}
                      {fieldNames[c.key]}
                    </label>
                    <p>原值　{c.previous || '尚未填写'}</p>
                    <p>新值　{c.value}</p>
                    <blockquote>原文　{c.source}</blockquote>
                  </div>
                ))}
                <button
                  type='button'
                  id='intake-coach-apply'
                  disabled={blocked || (candidates.length > 1 && !checked.length)}
                  onClick={() => apply(candidates.length === 1 ? [candidates[0].key] : checked)}
                >
                  {candidates.length === 1 ? '使用新值' : '填入已核对字段'}
                </button>
                <button
                  type='button'
                  id='intake-coach-keep'
                  onClick={() => {
                    setCandidates([])
                    setChecked([])
                    setNotice('已保留原生表单中的值。')
                  }}
                >
                  保留原值
                </button>
              </section>
            )}
          </>
        )}
        {children && (
          <div className='ic-advanced' hidden={!!checking}>
            <button
              type='button'
              disabled={blocked || !!candidates.length}
              aria-expanded={advanced}
              onClick={() => {
                setOpened(true)
                setAdvanced((v) => !v)
              }}
            >
              {advanced ? '返回简短指令' : '复杂案情整理'}
            </button>
            {opened && <div hidden={!advanced}>{children}</div>}
          </div>
        )}
      </div>
      {mode !== 'manual' && notice && (
        <p id='intake-coach-status' role='status'>
          {notice}
        </p>
      )}
    </section>
  )
}
