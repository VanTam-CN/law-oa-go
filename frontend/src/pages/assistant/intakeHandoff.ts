// Keep case text out of the URL, browser history and persistent browser storage.
const allowed = [
  'title', 'description', 'caseType', 'businessArea', 'subArea', 'jurisdiction', 'disputeDate', 'sourceChannel', 'representationNote',
] as const
export type IntakePrefill = Partial<Record<(typeof allowed)[number], string>>

export const reviewedFieldKeys = ['description', 'representationNote', 'disputeDate'] as const
export type ReviewedFieldKey = (typeof reviewedFieldKeys)[number]
export type IntakeFieldSources = Partial<Record<ReviewedFieldKey, { value: string; quote: string; sources: number[] }>>
export type PreparedIntake = IntakePrefill & { reviewedSources?: IntakeFieldSources }

// Only display the quote next to the exact field value the lawyer reviewed.
export function matchingFieldSources(fields: IntakePrefill, raw: unknown): IntakeFieldSources | undefined {
  if (!raw || typeof raw !== 'object') return undefined
  const result: IntakeFieldSources = {}
  for (const key of reviewedFieldKeys) {
    const item = (raw as Record<string, Partial<NonNullable<IntakeFieldSources[ReviewedFieldKey]>>>)[key]
    if (!item || !fields[key] || item.value !== fields[key] || typeof item.quote !== 'string' ||
        !item.quote.trim() || !Array.isArray(item.sources) || !item.sources.length || item.sources.length > 8 ||
        !item.sources.every(n => Number.isInteger(n) && n >= 1 && n <= 8)) continue
    result[key] = { value: item.value, quote: item.quote, sources: [...item.sources] }
  }
  return Object.keys(result).length ? result : undefined
}

let pending: { ticket: string; token: string; actor: string; fields: PreparedIntake } | undefined

export function prepareIntakeHandoff(actor: string, token: string, fields: IntakePrefill, sources?: IntakeFieldSources) {
  if (!actor || !token) throw new Error('请重新登录后填写接案表。')
  const selected: PreparedIntake = {}
  for (const key of allowed) {
    const value = fields[key]
    if (typeof value === 'string' && value.trim()) selected[key] = value.trim()
  }
  if (!Object.keys(selected).length) throw new Error('请选择要填入的字段。')
  const reviewed = matchingFieldSources(selected, sources)
  if (reviewed) selected.reviewedSources = reviewed
  const ticket = Array.from(crypto.getRandomValues(new Uint32Array(4)), n => n.toString(16).padStart(8, '0')).join('')
  pending = { ticket, actor, token, fields: selected }
  return ticket
}

export function readIntakeHandoff(ticket: unknown, actor: string, token: string) {
  if (pending && pending.ticket === ticket && pending.actor === actor && pending.token === token) return pending.fields
  return undefined
}

export function releaseIntakeHandoff(ticket: unknown) {
  if (pending?.ticket === ticket) pending = undefined
}
