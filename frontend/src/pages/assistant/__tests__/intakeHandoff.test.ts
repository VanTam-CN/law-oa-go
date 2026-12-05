import { prepareIntakeHandoff, readIntakeHandoff, releaseIntakeHandoff } from '../intakeHandoff'

test('only selected text fields move to a new editor in the same signed-in session', () => {
  const fields = { title: '虚构委托', representationNote: '我代表虚构甲方', clientId: 42, intakeId: 'other-draft' }
  const ticket = prepareIntakeHandoff('actor', 'session', fields)
  expect(readIntakeHandoff(ticket, 'other', 'session')).toBeUndefined()
  expect(readIntakeHandoff(ticket, 'actor', 'other')).toBeUndefined()
  expect(readIntakeHandoff(ticket, 'actor', 'session')).toEqual({ title: '虚构委托', representationNote: '我代表虚构甲方' })
  expect(ticket).not.toContain('虚构委托')
  releaseIntakeHandoff(ticket)
  expect(readIntakeHandoff(ticket, 'actor', 'session')).toBeUndefined()
})

test('keeps only value-bound review sources inside the same temporary handoff', () => {
  const date = { value: '2026-11-22', quote: '改为11月22日', sources: [3] }
  const ticket = prepareIntakeHandoff('A', 'token', { disputeDate: date.value, description: '新摘要' }, {
    disputeDate: date, description: { ...date, value: '旧摘要' },
  })
  expect(readIntakeHandoff(ticket, 'A', 'token')?.reviewedSources).toEqual({ disputeDate: date })
  releaseIntakeHandoff(ticket)
})
