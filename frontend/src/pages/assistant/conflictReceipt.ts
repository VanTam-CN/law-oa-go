export function verifiedReceiptResult({ task, result, error }: any, intakeId: string, taskId: string) {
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

  return result
}

export const reviewDecisionLabels = {
  no_conflict: '无冲突',
  confirmed_conflict: '确认冲突',
  false_positive: '误报',
  insufficient_information: '信息不足',
  waiver_requested: '申请豁免',
}

type ConflictOpinion = {
  id: number
  checkId: string
  decision: keyof typeof reviewDecisionLabels
  reviewerName: string
  createdAt: string
  notes: string
  evidenceHash?: string
}

export function verifiedReview(response: any, taskId: string): ConflictOpinion | null {
  // apiRequest 保留 data 为空的成功信封。
  if (response === null || (response?.success === true && response.data == null)) return null
  if (!response?.id || response.checkId !== taskId ||
      !Object.prototype.hasOwnProperty.call(reviewDecisionLabels, response.decision) || typeof response.notes !== 'string' ||
      typeof response.reviewerName !== 'string' || typeof response.createdAt !== 'string') {
    throw new Error('复核意见与本次回执不符')
  }
  return response
}
