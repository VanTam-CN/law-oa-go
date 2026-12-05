import { useCallback, useEffect, useState, type ReactNode } from 'react'

type Props = {
  intakeId: string
  taskId: string
  apiRequest: (path: string) => Promise<any>
  autoOpen?: boolean
  children?: ReactNode
}

type Receipt = { decision: string; coverage: string }

function readReceipt({ task, result, error }: any, intakeId: string, taskId: string): Receipt {
  if (
    error ||
    task?.taskId !== taskId ||
    task.checkId !== taskId ||
    task.intakeId !== intakeId ||
    task.status !== 'COMPLETED' ||
    result?.checkId !== taskId
  ) {
    throw new Error('回执与草稿或任务不符')
  }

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
    coverage:
      coverageStatus === 'COMPLETE'
        ? '当时已登记的数据源覆盖完整'
        : '覆盖受限，未覆盖的档案需人工核实',
  }
}

function ReceiptSection({ intakeId, taskId, apiRequest, autoOpen, children }: Props) {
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
    <section aria-label='历史检测回执'>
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
        {typeof view === 'object' && (
          <>
            <p>历史决策：{view.decision}</p>
            <p>历史覆盖情况：{view.coverage}</p>
            <p>请由独立冲突核查人核实主体身份和档案范围。如主体资料已变更，请按最新资料重新检测。</p>
          </>
        )}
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
