import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { verifiedReceiptResult, verifiedReview, reviewDecisionLabels } from './conflictReceipt'

type Props = {
  intakeId: string
  taskId: string
  apiRequest: (path: string) => Promise<any>
  forReview?: boolean
  autoOpen?: boolean
  children?: ReactNode
}

type Receipt = {
  decision: string
  coverage: string
  coverageLimited: boolean
  notice?: string
  recommendation?: string
}

function readReceipt(response: unknown, intakeId: string, taskId: string): Receipt {
  const result = verifiedReceiptResult(response, intakeId, taskId)
  const { status, coverageStatus } = result.decision ?? {}
  let decision: string
  switch (status) {
    case 'REVIEW_REQUIRED':
      decision = '待独立人工复核'
      break
    case 'CLEAR':
      decision = coverageStatus === 'COMPLETE' && result.decision.requiresManualReview !== true
        ? '上次检测未发现可识别冲突' : '待独立人工复核'
      break
    case 'BLOCKED':
      decision = '上次检测提示暂停接案'
      break
    default:
      throw new Error('无法识别历史决策')
  }
  if (coverageStatus !== 'COMPLETE' && coverageStatus !== 'COVERAGE_LIMITED') {
    throw new Error('无法识别历史覆盖范围')
  }
  return {
    decision,
    coverageLimited: coverageStatus === 'COVERAGE_LIMITED',
    notice: typeof result.decision.coverageNotice === 'string' ? result.decision.coverageNotice : undefined,
    recommendation: typeof result.decision.recommendation === 'string' ? result.decision.recommendation : undefined,
    coverage:
      coverageStatus === 'COMPLETE'
        ? '当时已登记的数据源覆盖完整'
        : '覆盖受限，未覆盖的档案需人工核实',
  }
}

function ReceiptOpinion({ taskId, apiRequest }: Pick<Props, 'taskId' | 'apiRequest'>) {
  const [opinion, setOpinion] = useState<ReturnType<typeof verifiedReview> | 'loading' | 'error'>('loading')
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    let active = true
    setOpinion('loading')
    apiRequest(`/conflict/tasks/${encodeURIComponent(taskId)}/review`)
      .then(data => { if (active) setOpinion(verifiedReview(data, taskId)) })
      .catch(() => { if (active) setOpinion('error') })
    return () => { active = false }
  }, [taskId, apiRequest, attempt])

  if (opinion === 'loading') return <p>正在读取本次人工意见…</p>
  if (opinion === 'error') return <p>本次人工意见读取失败。
    <button type='button' onClick={() => setAttempt(value => value + 1)}>重试读取意见</button>
  </p>
  if (opinion === null) return <p>本次检测尚无已保存的人工意见。</p>
  return <>
    <p>已记录意见：{reviewDecisionLabels[opinion.decision]}　复核人：{opinion.reviewerName}</p>
    <p>复核时间：<time dateTime={opinion.createdAt}>{opinion.createdAt}</time></p>
    <p>复核依据：{opinion.notes}</p>
  </>
}

function ReceiptSection({ intakeId, taskId, apiRequest, autoOpen, forReview, children }: Props) {
  const [view, setView] = useState<'idle' | 'loading' | 'error' | Receipt>('idle')

  const load = useCallback(async () => {
    setView('loading')
    try {
      const response = await apiRequest(`/conflict/tasks/${encodeURIComponent(taskId)}/result`)
      setView(readReceipt(response, intakeId, taskId))
    } catch {
      setView('error')
    }
  }, [apiRequest, intakeId, taskId])
  useEffect(() => { if (autoOpen) void load() }, [autoOpen, load])

  return (
    <section aria-label={forReview ? '本次利冲复核' : '历史检测回执'}>
      {autoOpen && <p>检测编号：{taskId}</p>}
      {(!autoOpen || view === 'error') && <button
        id={autoOpen ? undefined : 'intake-coach-saved-receipt'}
        type='button'
        onClick={load}
        disabled={view === 'loading'}
      >
        {view === 'error' ? '重试查看上次检测回执' : '查看上次检测回执'}
      </button>}
      <div role='status'>
        {view === 'loading' && '正在读取上次检测回执…'}
        {view === 'error' && '暂时无法取得可核验的历史回执，请重试。'}
        {typeof view === 'object' && (forReview ? (
          <>
            <h3>本次利冲复核</h3>
            <p>检测状态：{view.decision}</p>
            <p>覆盖情况：{view.coverageLimited ? '覆盖受限' : view.coverage}</p>
            {view.notice && <p>覆盖说明：{view.notice}</p>}
            <p>回执建议：{view.recommendation || '回执未列出具体核对项。'}</p>
            {view.coverageLimited && <>
              <h4>建议人工核对</h4>
              <ul aria-label='建议人工核对'>
                <li>核实哪些权威台账和历史台账已导入，列出未覆盖的范围，确认哪些材料需要调卷。</li>
                <li>逐一核对双方全称、别名、主体标识及关联方。</li>
              </ul>
            </>}
            <ReceiptOpinion taskId={taskId} apiRequest={apiRequest} />
          </>
        ) : (
          <>
            <p>历史决策：{view.decision}</p>
            <p>历史覆盖情况：{view.coverage}</p>
            <p>请由独立冲突核查人核实主体身份和档案范围。如主体资料已变更，请按最新资料重新检测。</p>
          </>
        ))}
      </div>
      {typeof view === 'object' && children}
    </section>
  )
}

type HistoryRecord = { check_id: string; intake_revision: string }

export function ConflictHistory({ intakeId, apiRequest }: Pick<Props, 'intakeId' | 'apiRequest'>) {
  const [records, setRecords] = useState<HistoryRecord[]>()
  const [selected, setSelected] = useState('')
  const [state, setState] = useState<'idle' | 'loading' | 'error'>('idle')
  async function open() {
    setRecords(undefined)
    setSelected('')
    setState('loading')
    try {
      const data = await apiRequest(`/case-intakes/${encodeURIComponent(intakeId)}/conflict-history`)
      if (!Array.isArray(data?.records) || !data.records.every((r: HistoryRecord) =>
        typeof r?.check_id === 'string' && r.check_id.trim() && typeof r.intake_revision === 'string'
      )) throw new Error('invalid history')
      setRecords(data.records)
      setState('idle')
    } catch { setState('error') }
  }
  return <section aria-label='历次检测回执'>
    <button type='button' onClick={open} disabled={state === 'loading'}>查看历次检测回执</button>
    {state === 'loading' && <p role='status'>正在读取回执列表…</p>}
    {state === 'error' && <p role='alert'>回执列表读取失败，请重试。</p>}
    {records?.length === 0 && <p>这个草稿还没有检测回执。</p>}
    {records?.map(row => <p key={row.check_id}>
      <button type='button' aria-pressed={selected === row.check_id} onClick={() => setSelected(row.check_id)}>查看回执 {row.check_id}</button>
      {'　草稿版本：' + row.intake_revision}
    </p>)}
    {selected && <SavedConflictReceipt intakeId={intakeId} taskId={selected} apiRequest={apiRequest} autoOpen />}
  </section>
}

export default function SavedConflictReceipt(props: Props) {
  if (!props.intakeId.trim() || !props.taskId.trim()) return null
  // 切换草稿或任务即卸载旧回执，晚到的响应只关联原组件实例。
  return <ReceiptSection key={JSON.stringify([props.intakeId, props.taskId])} {...props} />
}
