import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { useAppStore } from '@/stores/useAppStore'
import { getToken, getUserInfo } from '@/utils/storage'
import './AssistantChat.css'

type Props = {
  apiRequest: <T>(path: string, init?: RequestInit) => Promise<T>
  onSettings: () => void
  onDrafts: () => void
  onFillNew?: (fields: Partial<Record<FieldKey, string>>) => void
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
type Preview = { fields: Field[]; questions: string[] }
type Settings = { configured: false } | { configured: true; version: string; model: string }

function verifiedPreview(data: Preview, statements: string[]): Preview {
  if (!Array.isArray(data?.fields) || !Array.isArray(data.questions))
    throw Object.assign(new Error('invalid preview'), { code: 'LLM_RESPONSE_INVALID' })
  const fields: Field[] = []
  for (const field of data.fields) {
    if (
      !field ||
      typeof field.key !== 'string' ||
      !Object.prototype.hasOwnProperty.call(labels, field.key) ||
      typeof field.value !== 'string' ||
      !field.value.trim() ||
      (field.key === 'caseType' && !caseTypes.has(field.value)) ||
      typeof field.quote !== 'string' ||
      !field.quote.trim() ||
      !statements.some((text) => text.includes(field.quote)) ||
      fields.some((existing) => existing.key === field.key)
    )
      continue
    fields.push({ key: field.key, value: field.value, quote: field.quote })
  }
  return { fields, questions: data.questions.filter((q) => typeof q === 'string' && q.trim()) }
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
  if (code === 'LLM_OUTPUT_TRUNCATED') return '模型在生成完整字段前已达到输出上限。可缩短陈述重试，或用原文摘要打开新表单。'
  if (code === 'LLM_EMPTY_REPLY') return '模型返回了空回复。陈述已保留，可重试或用原文摘要打开新表单。'
  if (code === 'LLM_RESPONSE_INVALID' || (typeof code === 'string' && code.startsWith('LLM_PREVIEW_')))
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
  session,
}: Props & { session: string }) {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [settingsError, setSettingsError] = useState('')
  const [notice, setNotice] = useState('')
  const [statements, setStatements] = useState([''])
  const [preview, setPreview] = useState<Preview | null>(null)
  const [selected, setSelected] = useState<FieldKey[]>([])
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
    setPreview(null)
    setSelected([])
  }, [])

  const resetVersion = useCallback(() => {
    invalidate()
    setStatements([''])
    setNotice('模型配置已变更，请重新输入本次接案陈述。')
  }, [invalidate])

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
          if (accessError(error)) setDenied(true)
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
  }, [invalidate, resetVersion, session])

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

  const original = statements.filter((text) => text.trim())
  const lengths = original.map((text) => Array.from(text).length)
  const limit = lengths.some((length) => length > 4000)
    ? '单段陈述最多 4000 字，请缩短后生成。'
    : lengths.reduce((a, b) => a + b, 0) > 16000
      ? '陈述合计最多 16000 字，请缩短后生成。'
      : ''
  const validSession = Boolean(session && !denied)
  const canGenerate =
    validSession && online && settings?.configured && statements[0].trim() && !limit && !busy
  const fallback =
    original.length > 0 && !preview?.fields.length && !busy && Boolean(settings || settingsError)

  function edit(next: string[]) {
    invalidate()
    setNotice(preview || busy ? '陈述已更新，请重新生成预览。' : '')
    setStatements(next)
  }

  async function run(action: 'preview' | 'fill') {
    if (!canGenerate || turn.current || session !== sessionKey() || !settings?.configured) return
    const request = new AbortController()
    turn.current = request
    setBusy(action)
    setNotice('')
    if (action === 'preview') {
      setPreview(null)
      setSelected([])
    }
    const current = () => !request.signal.aborted && session === sessionKey()
    try {
      const latest = await readSettings()
      if (!current() || !latest?.configured || latest.version !== settings.version) return
      if (action === 'fill') {
        const fields = preview?.fields.filter((field) => selected.includes(field.key))
        if (fields?.length)
          onFillNew?.(Object.fromEntries(fields.map((field) => [field.key, field.value])))
        return
      }
      const data = await apiRequest<Preview>('/case-intake-assist/intake-preview', {
        method: 'POST',
        signal: request.signal,
        body: JSON.stringify({ saved_model_version: latest.version, statements: original }),
      })
      if (!current()) return
      const result = verifiedPreview(data, original)
      setPreview(result)
      if (!result.fields.length)
        setNotice('没有可核对原文的候选字段。可补充陈述后再生成，或直接使用原文。')
    } catch (error) {
      if (!current()) return
      if ((error as { code?: string } | null)?.code === 'MODEL_SETTINGS_CHANGED') {
        resetVersion()
        version.current = null
        setSettings(null)
        void readSettings()
      } else if (accessError(error)) {
        invalidate()
        setDenied(true)
        setSettings(null)
        setSettingsError(accessError(error))
      } else {
        setNotice(replyError(error))
      }
    } finally {
      if (turn.current === request) {
        turn.current = null
        setBusy(null)
      }
    }
  }

  return (
    <section className='intake-prep' aria-labelledby='prep-title'>
      <header className='ip-heading'>
        <div>
          <h1 id='prep-title'>接案助手</h1>
          <p>将当事人陈述整理为新建接案表单，逐项核对后带入。</p>
        </div>
        <nav aria-label='接案工具'>
          <button onClick={onDrafts}>接案草稿</button>
          <button onClick={onSettings}>模型设置</button>
        </nav>
      </header>
      <section className='ip-sheet' aria-labelledby='statement-title'>
        <h2 id='statement-title'>接案陈述</h2>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            void run('preview')
          }}
        >
          {statements.map((text, index) => (
            <div className='ip-statement' key={index}>
              <label htmlFor={'intake-statement-' + index}>
                {index ? '补充陈述 ' + index : '初始陈述'}
              </label>
              <textarea
                id={'intake-statement-' + index}
                value={text}
                rows={index ? 3 : 4}
                autoFocus={index > 0}
                placeholder={
                  index
                    ? '补充事实、更正原话，或回答下方待确认问题…'
                    : '请写下当事人的原话，例如争议经过、时间地点和委托诉求…'
                }
                onChange={(event) =>
                  edit(
                    statements.map((existing, i) => (i === index ? event.target.value : existing)),
                  )
                }
              />
            </div>
          ))}
          <div className='ip-actions'>
            <button
              type='button'
              disabled={statements.length >= 8 || !statements[statements.length - 1].trim()}
              onClick={() => edit([...statements, ''])}
            >
              补充陈述
            </button>
            <button type='submit' className='ip-primary' disabled={!canGenerate}>
              {busy === 'preview' ? '正在生成预览…' : '生成接案预览'}
            </button>
          </div>
        </form>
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
          {notice && <p>{notice}</p>}
          {limit && <p>{limit}</p>}
        </div>
        <p className='ip-note'>生成预览会将以上陈述发送给已配置的模型服务。预览仅在本页保留。</p>
      </section>
      {preview && (
        <section className='ip-sheet' aria-labelledby='preview-title'>
          <h2 id='preview-title'>接案字段预览</h2>
          {preview.fields.length > 0 && (
            <>
              <p className='ip-subtitle'>勾选已核对的字段。请结合上下文和后续更正，确认原文支持候选值。</p>
              {preview.fields.map((field) => (
                <div className='ip-field' key={field.key}>
                  <label>
                    <input
                      type='checkbox'
                      data-field={field.key}
                      aria-label={labels[field.key]}
                      checked={selected.includes(field.key)}
                      disabled={!!busy}
                      onChange={(event) =>
                        setSelected(
                          event.target.checked
                            ? [...selected, field.key]
                            : selected.filter((key) => key !== field.key),
                        )
                      }
                    />
                    <span>{labels[field.key]}</span>
                  </label>
                  <div className='ip-value'>
                    {field.key === 'caseType' ? caseTypes.get(field.value) : field.value}
                  </div>
                  <blockquote>
                    <small>
                      陈述 {statements.findIndex((text) => text.includes(field.quote)) + 1} · 原文
                    </small>
                    <span>{field.quote}</span>
                  </blockquote>
                </div>
              ))}
            </>
          )}
          {preview.questions.length > 0 && (
            <div className='ip-questions'>
              <h3>待确认问题</h3>
              <ul>
                {preview.questions.map((q, i) => (
                  <li key={i}>{q}</li>
                ))}
              </ul>
            </div>
          )}
          {preview.fields.length > 0 && (
            <>
              <button
                className='ip-primary'
                disabled={!onFillNew || !selected.length || !canGenerate}
                onClick={() => void run('fill')}
              >
                填入新建接案表单
              </button>
              <p className='ip-note'>仅带入已选字段，保存由你在新表单中确认。</p>
            </>
          )}
        </section>
      )}
      {fallback && validSession && (
        <section className='ip-fallback' aria-label='手动建表'>
          <p>不使用 AI 结果，仅将你的陈述原文作为案情摘要。</p>
          <button
            disabled={!onFillNew}
            onClick={() => {
              if (session !== sessionKey() || denied) return
              onFillNew?.({ description: original.join('\n\n') })
            }}
          >
            以原文摘要打开新表单
          </button>
        </section>
      )}
    </section>
  )
}
