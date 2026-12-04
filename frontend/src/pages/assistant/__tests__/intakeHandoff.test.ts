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
