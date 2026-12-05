import { useState } from 'react'

type Props = {
  intakeId: string
  taskId: string
  apiRequest: (path: string) => Promise<any>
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

function ReceiptSection({ intakeId, taskId, apiRequest }: Props) {
  const [view, setView] = useState<'idle' | 'loading' | 'error' | Receipt>('idle')

  async function load() {
    setView('loading')
    try {
      const response = await apiRequest(`/conflict/tasks/${encodeURIComponent(taskId)}/result`)
      setView(readReceipt(response, intakeId, taskId))
    } catch {
      setView('error')
    }
  }

  return (
    <section aria-label='历史检测回执'>
      <button
        id='intake-coach-saved-receipt'
        type='button'
        onClick={load}
        disabled={view === 'loading'}
      >
        {view === 'error' ? '重试查看上次检测回执' : '查看上次检测回执'}
      </button>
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
    </section>
  )
}

export default function SavedConflictReceipt(props: Props) {
  if (!props.intakeId.trim() || !props.taskId.trim()) return null
  // 切换草稿或任务即卸载旧回执，晚到的响应只关联原组件实例。
  return <ReceiptSection key={JSON.stringify([props.intakeId, props.taskId])} {...props} />
}
