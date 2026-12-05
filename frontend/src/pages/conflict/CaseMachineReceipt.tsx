import { useState } from 'react'

type Props = {
  taskId: string
  caseId: string
  apiRequest: (path: string) => Promise<any>
}

export default function CaseMachineReceipt({ taskId, caseId, apiRequest }: Props) {
  const [receipt, setReceipt] = useState<'idle' | 'loading' | 'error' | { status: string; recommendation: string }>('idle')

  async function read() {
    setReceipt('loading')
    try {
      const { task, result, error } = await apiRequest(`/conflict/tasks/${encodeURIComponent(taskId)}/result`)
      const decision = result?.decision
      if (error || task?.taskId !== taskId || task.checkId !== taskId || task.subjectCaseId !== caseId ||
          task.status !== 'COMPLETED' || result?.checkId !== taskId ||
          !['CLEAR', 'BLOCKED', 'REVIEW_REQUIRED'].includes(decision?.status) ||
          typeof decision.recommendation !== 'string') throw new Error('无法核实机检回执')
      setReceipt({ status: decision.status, recommendation: decision.recommendation })
    } catch {
      setReceipt('error')
    }
  }

  return <section aria-label='机检历史回执'>
    <button type='button' onClick={read} disabled={receipt === 'loading'}>
      {receipt === 'error' ? '重试读取机检历史回执' : '查看机检历史回执'}
    </button>
    <div role='status'>
      {receipt === 'loading' && '正在读取本次机检回执…'}
      {receipt === 'error' && '无法取得可核实的原机检状态和建议。'}
      {typeof receipt === 'object' && <>
        <p>原机检状态：{receipt.status}</p>
        <p>原机检建议：{receipt.recommendation || '回执未提供建议'}</p>
      </>}
    </div>
  </section>
}
