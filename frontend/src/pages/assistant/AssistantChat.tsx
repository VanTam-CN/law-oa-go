import { useCallback, useEffect, useReducer, useRef, useState, useSyncExternalStore } from 'react'
import { useAppStore } from '@/stores/useAppStore'
import { getToken, getUserInfo } from '@/utils/storage'
import { disputeDateCorrection } from './disputeDateCorrection'
import { matchingFieldSources, type IntakeFieldSources, type IntakePrefill } from './intakeHandoff'
import './AssistantChat.css'

type Props = {
  apiRequest: <T>(path: string, init?: RequestInit) => Promise<T>
  onSettings: () => void
  onDrafts: () => void
  onFillNew?: (fields: IntakePrefill) => void
  onFillReviewed?: (fields: IntakePrefill, sources: IntakeFieldSources) => void
  onPendingChange?: (pending: boolean) => void
}
const labels = {
  title: '案件名称',
  description: '案情摘要',
  caseType: '案件类型',
  businessArea: '业务领域',
  subArea: '子领域',
  jurisdiction: '诉讼地',
  disputeDate: '争议发生日',
  sourceChannel: '案源渠道',
  representationNote: '我方代表（律师陈述）',
} as const
// Match the native intake select labels; keep its stored code for the handoff.
const caseTypes = new Map(
  Object.entries({
    commercial: '商事诉讼',
    civil: '民事',
    civil_litigation: '民事诉讼',
    construction: '建设工程',
    labor: '劳动争议',
    intellectual: '知识产权',
    criminal: '刑事',
    administrative: '行政',
    financial: '金融商事',
    ma: '并购重组',
  }),
)
type FieldKey = keyof typeof labels
type Field = { key: FieldKey; value: string; quote: string }
type SourceField = Field & { sources: number[] }
type Entry = { question: string; text: string; localDateCorrection?: boolean }
type Preview = { fields: Field[]; questions: string[] }
type Settings = { configured: false } | { configured: true; version: string; model: string }

const fieldQuestions: Partial<Record<FieldKey, string>> = {
  title: '这件事希望用什么案件名称？',
  description: '能简要说明事情经过吗？',
  caseType: '案件类型是什么？',
  businessArea: '属于哪个业务领域？',
  subArea: '具体是哪个子领域？',
  jurisdiction: '诉讼地是否已经确定？',
  disputeDate: '争议发生在哪一天？',
  sourceChannel: '这次咨询是通过什么渠道来的？',
}

function verifiedPreview(data: Preview, history: Entry[]) {
  if (!Array.isArray(data?.fields) || !Array.isArray(data.questions))
    throw Object.assign(new Error('invalid preview'), { code: 'LLM_RESPONSE_INVALID' })
  const fields: SourceField[] = []
  for (const field of data.fields) {
    if (
      !field ||
      typeof field.key !== 'string' ||
      field.key === 'representationNote' ||
      !Object.prototype.hasOwnProperty.call(labels, field.key) ||
      typeof field.value !== 'string' ||
      !field.value.trim() ||
      (field.key === 'caseType' && !caseTypes.has(field.value)) ||
      typeof field.quote !== 'string' ||
      !field.quote.trim() ||
      fields.some((existing) => existing.key === field.key)
    )
      continue
    // A local correction already has a review decision; its old date is not fresh evidence.
    const matches = history.flatMap((entry, i) =>
      !entry.localDateCorrection && entry.text.includes(field.quote) ? [i + 1] : [],
    )
    if (!matches.length) continue
    const exact = matches.filter(
      (n) =>
        history[n - 1].question === fieldQuestions[field.key] &&
        history[n - 1].text.trim() === field.quote.trim(),
    )
    fields.push({
      key: field.key,
      value: field.value,
      quote: field.quote,
      sources: exact.length ? exact : matches,
    })
  }
  return { fields, questions: data.questions.filter((q) => typeof q === 'string' && q.trim()) }
}

const representationQuestion = '你代表哪一方？'
const supplementQuestion = '还有哪些事实需要补充或更正？'
const pendingRole =
  /尚待|待确定|待确认|未定|未确定|未确认|不确定|不知道|不清楚|不明确|没定|没确定|没确认|没联系|未联系|联系不上|不详|暂不|还没|未明确/
export function representationQuote(text: string, directAnswer: boolean, matter: string) {
  const raw = text.trim()
  const declaration =
    /^(?:(?:刚才说反了|刚才说错了|更正|改口|补充|纠正|修正)[，,：:\s]*)?(?:我方|我们|我)(?:现在|实际)?(?:代表|代理)/.exec(
      raw,
    )
  if (!directAnswer && !declaration) return ''
  const prefix = declaration?.[0] ?? ''
  const rest = raw.slice(prefix.length)
  // Direct confirmation requires the whole answer. Follow-ups may include another sentence after the declaration.
  const sentence = directAnswer ? rest : rest.split(/(?<=[。！!])/u)[0]
  const party = /^([\p{L}\p{N}·]+)(?:（(?:原告|被告)）|\((?:原告|被告)\))?[。！!.]?$/u.exec(
    sentence,
  )?.[1]
  if (
    !party ||
    pendingRole.test(party) ||
    /可能|也许|大概|似乎|应该|或|也说不准|好像|不一定|估计|猜|暂时|未必|不是|并非|说是|据说/.test(
      party,
    )
  )
    return ''
  if (/不对|说错|说反|口误|其实是|应当是|应该是|更正|改为|改成|改回/.test(rest)) return ''
  if (
    !declaration &&
    !/^(?:原告|被告|申请人|被申请人|上诉人|被上诉人|甲方|乙方)$/.test(party) &&
    !matter.includes(party) &&
    !/(?:公司|事务所|合作社|中心|协会)$/.test(party)
  )
    return ''
  return prefix + sentence
}

const emptyReview = {
  confirmed: [] as SourceField[],
  candidates: [] as SourceField[],
  dismissed: [] as SourceField[],
}
type Review = typeof emptyReview
type Decision =
  | { type: 'clear' | 'start' }
  | { type: 'preview'; fields: SourceField[] }
  | { type: 'dateCorrection'; field: SourceField }
  | { type: 'representative'; field: SourceField; explicit: boolean }
  | { type: 'confirm' | 'unconfirm' | 'keep'; field: SourceField }

function reviewFields(state: Review, decision: Decision): Review {
  const { confirmed, candidates, dismissed } = state
  switch (decision.type) {
    case 'clear':
      return emptyReview
    case 'start':
      return { ...state, candidates: [] }
    case 'dateCorrection':
      return {
        confirmed,
        candidates: [...candidates.filter((f) => f.key !== 'disputeDate'), decision.field],
        dismissed: [...dismissed, ...candidates.filter((f) => f.key === 'disputeDate')],
      }
    case 'preview': {
      // Only the lawyer's reply can supply a representation note.
      const additions = decision.fields.filter(
        (f) =>
          !confirmed.some((c) => c.key === f.key && c.value === f.value) &&
          !dismissed.some(
            (d) =>
              d.key === f.key &&
              d.value === f.value &&
              f.sources.every((n) => d.sources.includes(n)),
          ),
      )
      return {
        ...state,
        candidates: [...candidates.filter((f) => f.key === 'representationNote'), ...additions],
      }
    }
    case 'representative': {
      const field = decision.field
      const prior = confirmed.find((f) => f.key === field.key)
      if (prior?.value === field.value) return state
      const others = candidates.filter((f) => f.key !== field.key)
      return !prior && decision.explicit
        ? { ...state, confirmed: [...confirmed, field], candidates: others }
        : { ...state, candidates: [...others, field] }
    }
    case 'confirm':
      return {
        // Replacing a confirmed value retires its evidence, not future statements about that value.
        dismissed: [
          ...dismissed,
          ...confirmed.filter(
            (f) => f.key === decision.field.key && f.value !== decision.field.value,
          ),
        ],
        confirmed: [...confirmed.filter((f) => f.key !== decision.field.key), decision.field],
        candidates: candidates.filter((f) => f.key !== decision.field.key),
      }
    case 'unconfirm':
      return {
        dismissed,
        confirmed: confirmed.filter((f) => f.key !== decision.field.key),
        candidates: [...candidates.filter((f) => f.key !== decision.field.key), decision.field],
      }
    case 'keep':
      return {
        confirmed,
        dismissed: [...dismissed, decision.field],
        candidates: candidates.filter((f) => f.key !== decision.field.key),
      }
  }
}

function fieldValue(field: Field) {
  return field.key === 'caseType' ? caseTypes.get(field.value) : field.value
}

function Source({ field }: { field: SourceField }) {
  return (
    <>
      <div className='ip-value'>{fieldValue(field)}</div>
      <blockquote>
        <small>
          {field.sources.length === 1
            ? `陈述 ${field.sources[0]} · 原文`
            : `可能出处：陈述 ${field.sources.join('、')}，请核对上下文`}
        </small>
        <span>{field.quote}</span>
      </blockquote>
    </>
  )
}

function sessionKey() {
  const { user, isAuthenticated } = useAppStore.getState()
  const token = getToken()
  return token && isAuthenticated && user?.id != null && user.id === getUserInfo()?.id
    ? `${user.id}/${token}`
    : ''
}
function subscribeSession(notify: () => void) {
  const unsubscribe = useAppStore.subscribe(notify)
  window.addEventListener('storage', notify)
  return () => {
    unsubscribe()
    window.removeEventListener('storage', notify)
  }
}
function subscribeNetwork(notify: () => void) {
  window.addEventListener('online', notify)
  window.addEventListener('offline', notify)
  return () => {
    window.removeEventListener('online', notify)
    window.removeEventListener('offline', notify)
  }
}
function accessError(error: unknown) {
  const { status, code } = (error ?? {}) as { status?: number; code?: string }
  if (status === 401 || code === 'ACCESS_SESSION_REQUIRED') return '登录已失效，请重新登录。'
  if (status === 403 || code === 'ASSISTANT_DISABLED')
    return '当前账号没有接案助手使用权限，请联系管理员。'
  return ''
}

function replyError(error: unknown) {
  const { code, status } = (error ?? {}) as { code?: string; status?: number }
  if (code === 'LLM_API_KEY_INVALID')
    return '模型服务拒绝了 API Key。请到模型设置更新 Key，测试连接后重试。'
  if (code === 'LLM_RATE_LIMITED' || status === 429) return '模型服务已限流，请稍后重新发送。'
  if (status === 504 || status === 408 || code === 'LLM_TIMEOUT')
    return '等候模型答复超时，请稍后重试，或缩短陈述后再生成。'
  if (code === 'LLM_MODEL_UNAVAILABLE')
    return '当前模型不可用，请在模型设置中核对模型名称和使用权限。'
  if (code === 'LLM_BASE_URL_INVALID' || code === 'LLM_ORIGIN_MISMATCH')
    return '模型服务地址不可用，请在模型设置中核对地址并测试连接。'
  if (code === 'LLM_SENSITIVE_CONTENT_REJECTED')
    return '本轮内容触发凭据保护，请移除陈述中的凭据信息后重试。'
  if (code === 'LLM_OUTPUT_TRUNCATED')
    return '模型在生成完整字段前已达到输出上限。可缩短陈述重试，或用原文摘要打开新表单。'
  if (code === 'LLM_EMPTY_REPLY')
    return '模型返回了空回复。陈述已保留，可重试或用原文摘要打开新表单。'
  if (
    code === 'LLM_RESPONSE_INVALID' ||
    (typeof code === 'string' && code.startsWith('LLM_PREVIEW_'))
  )
    return '模型未返回有效的字段预览。请重试，或用原文摘要打开新表单。'
  return '未能生成接案预览，请检查网络和模型连接后重试。'
}

export default function AssistantChat(props: Props) {
  const session = useSyncExternalStore(subscribeSession, sessionKey)
  return <IntakePreparation key={session} {...props} session={session} />
}

function IntakePreparation({
  apiRequest,
  onSettings,
  onDrafts,
  onFillNew,
  onFillReviewed,
  onPendingChange,
  session,
}: Props & { session: string }) {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [settingsError, setSettingsError] = useState('')
  const [notice, setNotice] = useState('')
  const [entries, setEntries] = useState<Entry[]>([])
  const [input, setInput] = useState('')
  const [question, setQuestion] = useState('')
  const [review, dispatch] = useReducer(reviewFields, emptyReview)
  const [failed, setFailed] = useState(false)
  const [busy, setBusy] = useState<'preview' | 'fill' | null>(null)
  const [denied, setDenied] = useState(false)
  const online = useSyncExternalStore(subscribeNetwork, () => navigator.onLine)
  const version = useRef<string | null>(null)
  const turn = useRef<AbortController | null>(null)
  const reading = useRef<Promise<Settings | null> | null>(null)
  const lifetime = useRef<AbortController | null>(null)
  const api = useRef(apiRequest)
  api.current = apiRequest

  const invalidate = useCallback(() => {
    turn.current?.abort()
    turn.current = null
    setBusy(null)
  }, [])

  const clearMatter = useCallback(() => {
    invalidate()
    setEntries([])
    setInput('')
    setQuestion('')
    setFailed(false)
    setNotice('')
    dispatch({ type: 'clear' })
  }, [invalidate])

  const resetVersion = useCallback(() => {
    clearMatter()
    setNotice('模型配置已变更，请重新输入本次接案陈述。')
  }, [clearMatter])

  const readSettings = useCallback(() => {
    const signal = lifetime.current?.signal
    if (!session || session !== sessionKey() || !signal || signal.aborted)
      return Promise.resolve(null)
    if (reading.current) return reading.current
    const current = () => !signal.aborted && session === sessionKey()
    const read = new AbortController()
    const abort = () => read.abort()
    signal.addEventListener('abort', abort, { once: true })
    const timer = window.setTimeout(abort, 15000)
    reading.current = api
      .current<Settings>('/case-intake-assist/model-settings', {
        method: 'GET',
        signal: read.signal,
      })
      .then((data) => {
        if (!current()) return null
        if (read.signal.aborted) throw new Error('read timed out')
        if (
          typeof data?.configured !== 'boolean' ||
          (data.configured && (!data.version?.trim() || !data.model?.trim()))
        )
          throw Object.assign(new Error('invalid metadata'), { code: 'EMPTY_SETTINGS' })
        const next = data.configured ? data.version : ''
        if (version.current !== null && version.current !== next) resetVersion()
        version.current = next
        setDenied(false)
        setSettings(data)
        setSettingsError('')
        return data
      })
      .catch((error) => {
        if (current()) {
          invalidate()
          if (accessError(error)) {
            clearMatter()
            setDenied(true)
          }
          setSettings(null)
          const { code, status } = (error ?? {}) as { code?: string; status?: number }
          const timedOut = read.signal.aborted || status === 408 || status === 504
          setSettingsError(
            accessError(error) ||
              (timedOut
                ? '读取模型设置超时，请检查网络后重新读取。'
                : code === 'EMPTY_SETTINGS'
                  ? '模型设置未返回有效内容，请重新读取或前往模型设置检查。'
                  : '未能读取模型设置，请检查连接后重试。'),
          )
        }
        return null
      })
      .finally(() => {
        window.clearTimeout(timer)
        signal.removeEventListener('abort', abort)
        if (!signal.aborted) reading.current = null
      })
    return reading.current
  }, [clearMatter, invalidate, resetVersion, session])

  useEffect(() => {
    lifetime.current = new AbortController()
    void readSettings()
    window.addEventListener('focus', readSettings)
    window.addEventListener('online', readSettings)
    return () => {
      window.removeEventListener('focus', readSettings)
      window.removeEventListener('online', readSettings)
      lifetime.current?.abort()
      reading.current = null
      turn.current?.abort()
    }
  }, [readSettings])

  const started = entries.length > 0
  const pending = Boolean(
    input.trim() || started || review.candidates.length || review.confirmed.length,
  )
  useEffect(() => {
    onPendingChange?.(pending)
  }, [onPendingChange, pending])
  useEffect(() => () => onPendingChange?.(false), [onPendingChange])
  const validSession = Boolean(session && session === sessionKey() && !denied)
  const repQuestion = question === representationQuestion
  const confirmed = review.confirmed
  const fields = [
    ...confirmed,
    ...review.candidates.filter((f) => !confirmed.some((c) => c.key === f.key)),
  ]
  const conflicts = review.candidates.filter((f) =>
    confirmed.some((c) => c.key === f.key && c.value !== f.value),
  )
  const total = [...entries.map((e) => e.text), input].reduce(
    (n, text) => n + Array.from(text).length,
    0,
  )
  const limit =
    entries.length >= 8
      ? '本案已达 8 段陈述上限，可核对后带入表单。'
      : Array.from(input).length > 4000 || total > 16000
        ? '每段最多 4000 字，合计最多 16000 字。请缩短本次输入。'
        : ''
  const canSubmit = validSession && !busy && input.trim() && !limit
  const fallback = !busy && (failed || !!settingsError || settings?.configured === false || !online)
  const hasFill = !!(onFillReviewed || onFillNew)
  const canFill = validSession && hasFill && !busy && !conflicts.length && !input.trim()
  const raw = started ? entries[0].text : input
  const hasDescription = confirmed.some((f) => f.key === 'description')

  function fill(fields: IntakePrefill = {}) {
    const reviewed = Object.fromEntries(confirmed.map((f) => [f.key, f.value]))
    const prefill = { ...fields, ...reviewed }
    if (onFillReviewed) {
      const evidence = Object.fromEntries(confirmed.map((f) => [f.key, f]))
      onFillReviewed(prefill, matchingFieldSources(reviewed, evidence) ?? {})
    } else onFillNew?.(prefill)
  }

  async function run(action: 'preview' | 'fill', history: Entry[]) {
    if (!validSession || !online || conflicts.length || session !== sessionKey()) return
    invalidate()
    const request = new AbortController()
    turn.current = request
    setBusy(action)
    setNotice('')
    if (action === 'preview') {
      dispatch({ type: 'start' })
      setFailed(false)
    }
    const current = () => !request.signal.aborted && session === sessionKey()
    try {
      const latest = await readSettings()
      if (!current() || !latest) return
      if (action === 'fill') {
        if (confirmed.length && !conflicts.length) fill()
        return
      }
      if (!latest.configured) return
      const statements = history.map((e) => e.text)
      const data = await apiRequest<Preview>('/case-intake-assist/intake-preview', {
        method: 'POST',
        signal: request.signal,
        body: JSON.stringify({
          saved_model_version: latest.version,
          statements,
          prompts: history.map((e) => e.question),
        }),
      })
      if (!current()) return
      const result = verifiedPreview(data, history)
      dispatch({ type: 'preview', fields: result.fields })
      const last = history[history.length - 1]
      const clarifyRole =
        last.question === representationQuestion &&
        !pendingRole.test(last.text) &&
        !representationQuote(last.text, true, history[0].text)
      setQuestion(
        clarifyRole
          ? representationQuestion
          : result.questions.find((q) => q !== representationQuestion) || supplementQuestion,
      )
      if (!result.fields.length) {
        setFailed(true)
        setNotice('本轮没有可核对原文的新候选，已确认内容仍保留。')
      }
    } catch (error) {
      if (!current()) return
      if ((error as { code?: string } | null)?.code === 'MODEL_SETTINGS_CHANGED') {
        resetVersion()
        version.current = null
        setSettings(null)
        void readSettings()
      } else if (accessError(error)) {
        clearMatter()
        setDenied(true)
        setSettings(null)
        setSettingsError(accessError(error))
      } else {
        setFailed(true)
        setNotice(replyError(error))
      }
    } finally {
      if (turn.current === request) {
        turn.current = null
        setBusy(null)
      }
    }
  }

  function submit() {
    if (!canSubmit || conflicts.length || session !== sessionKey()) return
    const text = input
    const date = confirmed.find((f) => f.key === 'disputeDate')
    const correction = date && disputeDateCorrection(text, date.value)
    const history = [...entries, { question, text, localDateCorrection: !!correction }]
    setEntries(history)
    setInput('')
    setNotice('')
    if (!started) {
      setQuestion(representationQuestion)
      return
    }
    setQuestion(supplementQuestion)
    if (correction) {
      setNotice(correction.notice)
      if (correction.value) {
        dispatch({
          type: 'dateCorrection',
          field: {
            key: 'disputeDate',
            value: correction.value,
            quote: text.trim(),
            sources: [history.length],
          },
        })
      }
      return
    }
    if (online) void run('preview', history)
    else {
      invalidate()
      dispatch({ type: 'start' })
      setFailed(true)
    }
    const note = representationQuote(text, repQuestion, history[0].text)
    if (note) {
      dispatch({
        type: 'representative',
        explicit: repQuestion,
        field: { key: 'representationNote', value: note, quote: note, sources: [history.length] },
      })
    }
  }

  return (
    <section className='intake-prep' aria-labelledby='prep-title'>
      <header className='ip-heading'>
        <div>
          <h1 id='prep-title'>接案助手</h1>
          <p>从当事人的陈述开始，逐项确认要带入新表单的事实。</p>
        </div>
        <nav aria-label='接案工具'>
          {started && (
            <button id='intake-new-matter' onClick={clearMatter}>
              开始新案
            </button>
          )}
          <button onClick={onDrafts}>接案草稿</button>
          <button onClick={onSettings}>模型设置</button>
        </nav>
      </header>

      <section className='ip-sheet' aria-labelledby='intake-question'>
        {started && (
          <details className='ip-history'>
            <summary>查看本案陈述（{entries.length}）</summary>
            <ol>
              {entries.map((e, i) => (
                <li key={i}>
                  <strong>{e.question || '初始陈述'}</strong>
                  <p>{e.text}</p>
                </li>
              ))}
            </ol>
          </details>
        )}
        <h2 id='intake-question' aria-live='polite'>
          {started ? question : '请先说说这件案子'}
        </h2>
        {repQuestion && (
          <p>
            请用一句话回答，例如“我代表张三”“原告”或“被告”，也可答“尚待确定”。客户档案需在表单中另选。
          </p>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault()
            submit()
          }}
        >
          <div className='ip-statement'>
            <label htmlFor={started ? 'intake-answer' : 'intake-statement-0'}>
              {started ? '本轮答复' : '初始陈述'}
            </label>
            <textarea
              id={started ? 'intake-answer' : 'intake-statement-0'}
              rows={started ? 2 : 4}
              value={input}
              disabled={!validSession || !!busy}
              onChange={(e) => setInput(e.target.value)}
              placeholder={
                started ? '输入答复、补充事实或更正先前的陈述…' : '写下案情，例如甲诉乙侵权…'
              }
            />
          </div>
          <div className='ip-actions'>
            {started &&
              (repQuestion ? (
                <button
                  type='button'
                  disabled={!validSession || busy === 'fill'}
                  onClick={() => setInput('尚待确定')}
                >
                  尚待确定
                </button>
              ) : (
                <button
                  type='button'
                  disabled={!validSession || !!busy}
                  onClick={() => setQuestion(representationQuestion)}
                >
                  更正代表方
                </button>
              ))}
            <button
              id={started ? 'intake-submit-answer' : 'intake-start'}
              className='ip-primary'
              type='submit'
              disabled={!canSubmit || !!conflicts.length}
            >
              {started ? (repQuestion ? '确认本答复并整理' : '提交答复并整理') : '开始接案问答'}
            </button>
          </div>
        </form>
        <p className='ip-note'>
          {repQuestion ? '提交明确的代表方答复即确认这段原话。' : ''}
          首次提问和明确的争议日期更正在本页完成。使用模型整理时，历次陈述将发送给已配置的模型服务。
        </p>
        <div role='status' className='ip-status'>
          {!session ? (
            '请先登录。'
          ) : settingsError ? (
            <>
              {settingsError} <button onClick={readSettings}>重新读取</button>
            </>
          ) : !online ? (
            '网络已断开，陈述保留在本页。'
          ) : !settings ? (
            '正在读取模型设置…'
          ) : settings.configured ? (
            <>当前模型 · {settings.model}</>
          ) : (
            <>
              尚未配置个人模型。 <button onClick={onSettings}>前往设置</button>
            </>
          )}
          {busy && <p>{busy === 'preview' ? '正在整理本轮陈述…' : '正在核对当前设置…'}</p>}
          {notice && <p>{notice}</p>}
          {limit && <p>{limit}</p>}
          {conflicts.length > 0 && <p>请先处理下方新旧值，再提交下一条答复。</p>}
          {entries.length > 1 && (
            <button
              type='button'
              disabled={!!busy || !!input.trim() || !online || denied || !!conflicts.length}
              onClick={() => void run('preview', entries)}
            >
              重新整理本案陈述
            </button>
          )}
        </div>
      </section>
      {fields.length > 0 && (
        <section className='ip-sheet' aria-labelledby='preview-title'>
          <h2 id='preview-title'>接案字段核对</h2>
          <p className='ip-subtitle'>勾选即明确确认这个值及引用原文。后续整理保留已确认内容。</p>
          {fields.map((field) => {
            const accepted = confirmed.some((f) => f.key === field.key)
            const change = conflicts.find((f) => f.key === field.key)
            return (
              <div
                className='ip-field'
                key={field.key}
                data-confirmed={accepted ? field.key : undefined}
                data-conflict={change ? field.key : undefined}
              >
                <label>
                  <input
                    type='checkbox'
                    data-field={field.key}
                    aria-label={labels[field.key]}
                    checked={accepted}
                    disabled={!!busy || !!change}
                    onChange={(e) =>
                      dispatch({ type: e.target.checked ? 'confirm' : 'unconfirm', field })
                    }
                  />
                  {labels[field.key]}
                  {accepted && <small>已确认</small>}
                </label>
                <Source field={field} />
                {change && (
                  <div className='ip-conflict'>
                    <strong>新的陈述与已确认值不同</strong>
                    <Source field={change} />
                    <div className='ip-actions'>
                      <button
                        data-use-new={field.key}
                        disabled={!!busy}
                        onClick={() => dispatch({ type: 'confirm', field: change })}
                      >
                        使用新值
                      </button>
                      <button
                        data-keep-old={field.key}
                        disabled={!!busy}
                        onClick={() => dispatch({ type: 'keep', field: change })}
                      >
                        保留原值
                      </button>
                    </div>
                  </div>
                )}
              </div>
            )
          })}
          <button
            className='ip-primary'
            id='intake-fill-new'
            disabled={!canFill || !confirmed.length || !online}
            onClick={() => void run('fill', entries)}
          >
            填入新建接案表单
          </button>
          <p className='ip-note'>
            {conflicts.length
              ? '请先逐项处理新旧值。'
              : '只带入已确认内容，保存由你在新表单中确认。'}
          </p>
        </section>
      )}
      {fallback && validSession && raw.trim() && (
        <section className='ip-fallback' aria-label='手动建表'>
          <p>
            {hasDescription
              ? '保留已确认摘要及其他确认字段。'
              : '保留已确认字段，仅以初始陈述原文作为案情摘要。'}
          </p>
          <button
            disabled={!hasFill || !!conflicts.length || (started && !!input.trim())}
            onClick={() => {
              if (session !== sessionKey() || denied || conflicts.length) return
              fill({ description: raw })
            }}
          >
            {hasDescription ? '以已确认字段打开新表单' : '以原文摘要打开新表单'}
          </button>
        </section>
      )}
    </section>
  )
}
