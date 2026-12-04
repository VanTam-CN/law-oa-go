import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import {
  ArrowUpOutlined,
  CalendarOutlined,
  CommentOutlined,
  FileSearchOutlined,
  FolderOpenOutlined,
  FormOutlined,
  MessageOutlined,
  SettingOutlined,
} from '@ant-design/icons'
import { useAppStore } from '@/stores/useAppStore'
import { getToken, getUserInfo } from '@/utils/storage'
import './AssistantChat.css'

type Props = {
  apiRequest: <T>(path: string, init?: RequestInit) => Promise<T>
  onSettings: () => void
  onDrafts: () => void
}
type Message = { role: 'user' | 'assistant'; content: string }
type Settings = { configured: false } | { configured: true; version: string; model: string }
const starters = [
  [
    CommentOutlined,
    '准备首次访谈',
    '请帮我列一份首次接案访谈提纲，按当事人、争议经过和委托目标整理。',
  ],
  [
    CalendarOutlined,
    '梳理事实时间线',
    '请根据我接下来提供的陈述整理时间线，并标出日期或事实仍需核实的地方。',
  ],
  [
    FileSearchOutlined,
    '列出待补材料',
    '请根据我接下来提供的案情列出已有材料和待补材料，并说明各项材料用于核实什么事实。',
  ],
] as const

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
    return '等候模型答复超时，请稍后重试，或缩短问题后发送。'
  if (code === 'LLM_MODEL_UNAVAILABLE')
    return '当前模型不可用，请在模型设置中核对模型名称和使用权限。'
  if (code === 'LLM_BASE_URL_INVALID' || code === 'LLM_ORIGIN_MISMATCH')
    return '模型服务地址不可用，请在模型设置中核对地址并测试连接。'
  if (code === 'LLM_SENSITIVE_CONTENT_REJECTED')
    return '本轮内容触发凭据保护，请移除问题中的凭据信息，或改写问题后重试。'
  if (code === 'LLM_RESPONSE_INVALID') return '模型未返回可用文本，请重新发送或在设置中更换模型。'
  return '未能取得模型答复，请检查网络和模型连接后重新发送。'
}

export default function AssistantChat(props: Props) {
  const session = useSyncExternalStore(subscribeSession, sessionKey)
  return <Conversation key={session} {...props} session={session} />
}

function Conversation({ apiRequest, onSettings, onDrafts, session }: Props & { session: string }) {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [settingsError, setSettingsError] = useState('')
  const [notice, setNotice] = useState('')
  const [messages, setMessages] = useState<Message[]>([])
  const [input, setInput] = useState('')
  const [pending, setPending] = useState<Message | null>(null)
  const busy = pending !== null
  const online = useSyncExternalStore(subscribeNetwork, () => navigator.onLine)
  const editor = useRef<HTMLTextAreaElement>(null)
  const log = useRef<HTMLDivElement>(null)
  const version = useRef<string | null>(null)
  const turn = useRef<AbortController | null>(null)
  const reading = useRef<Promise<Settings | null> | null>(null)
  const lifetime = useRef<AbortController | null>(null)
  const api = useRef(apiRequest)
  api.current = apiRequest

  const resetConversation = useCallback(() => {
    turn.current?.abort()
    turn.current = null
    setPending(null)
    setMessages([])
    setInput('')
    setNotice('模型配置已变更，旧对话已清除。请重新输入问题。')
  }, [])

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
      .current<Settings>('/case-intake-assist/model-settings', { method: 'GET', signal: read.signal })
      .then((data) => {
        if (!current()) return null
        if (
          typeof data?.configured !== 'boolean' ||
          (data.configured && (!data.version?.trim() || !data.model?.trim()))
        )
          throw new Error('invalid metadata')
        const next = data.configured ? data.version : ''
        if (version.current !== null && version.current !== next) resetConversation()
        version.current = next
        setSettings(data)
        setSettingsError('')
        return data
      })
      .catch((error) => {
        if (current()) {
          setSettings(null)
          setSettingsError(accessError(error) || '未能读取模型设置，请检查连接后重试。')
        }
        return null
      })
      .finally(() => {
        window.clearTimeout(timer)
        signal.removeEventListener('abort', abort)
        if (!signal.aborted) reading.current = null
      })
    return reading.current
  }, [resetConversation, session])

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

  useEffect(() => {
    const last = log.current?.lastElementChild as HTMLElement | null
    if (last && log.current) log.current.scrollTop = last.offsetTop
  }, [messages, pending])

  const question = input.trim()
  const size = Array.from(question).length
  const historySize = messages.reduce(
    (total, message) => total + Array.from(message.content).length,
    0,
  )
  const full = messages.length >= 15 || historySize + size > 16000
  const limit =
    size > 4000
      ? '单条问题最多 4000 字，请缩短后发送。'
      : full
        ? '对话已达容量上限。可开启新对话，保留输入框中的问题。'
        : ''
  const canSend = Boolean(session && online && settings?.configured && question && !limit && !busy)
  async function send() {
    if (!canSend || !settings?.configured || turn.current || session !== sessionKey()) return
    const request = new AbortController()
    turn.current = request
    const current = () => !request.signal.aborted && session === sessionKey()
    const message: Message = { role: 'user', content: question }
    setPending(message)
    setInput('')
    setNotice('')
    try {
      const latest = await readSettings()
      if (!current()) return
      if (!latest?.configured || latest.version !== settings.version) {
        setInput(input)
        return
      }
      const outgoing = [...messages, message]
      const data = await apiRequest<{ reply: string }>('/case-intake-assist/chat', {
        method: 'POST',
        signal: request.signal,
        body: JSON.stringify({ saved_model_version: latest.version, messages: outgoing }),
      })
      if (!current()) return
      if (typeof data?.reply !== 'string' || !data.reply.trim()) {
        setInput(input)
        setNotice(replyError({ code: 'LLM_RESPONSE_INVALID' }))
        return
      }
      setMessages([...outgoing, { role: 'assistant', content: data.reply }])
    } catch (error) {
      if (!current()) return
      const { code } = (error ?? {}) as { code?: string }
      if (code === 'MODEL_SETTINGS_CHANGED') {
        resetConversation()
        version.current = null
        setSettings(null)
        void readSettings()
      } else {
        setInput(input)
        const denied = accessError(error)
        if (denied) {
          setSettings(null)
          setSettingsError(denied)
        } else {
          setNotice(replyError(error))
        }
      }
    } finally {
      if (turn.current === request) {
        turn.current = null
        setPending(null)
      }
    }
  }

  const empty = !busy && messages.length === 0
  return (
    <section className='assistant-chat' aria-labelledby='assistant-chat-title'>
      <header className='ac-heading'>
        <h1 id='assistant-chat-title'>
          <MessageOutlined aria-hidden />
          接案助手
        </h1>
        <nav aria-label='接案工具'>
          <button type='button' disabled={busy} onClick={onDrafts}>
            <FolderOpenOutlined aria-hidden />
            接案草稿
          </button>
          <button type='button' disabled={busy} onClick={onSettings}>
            <SettingOutlined aria-hidden />
            模型设置
          </button>
        </nav>
      </header>
      <div className={`ac-workspace ${empty ? 'ac-empty' : 'ac-active'}`}>
        {empty && (
          <div className='ac-welcome'>
            <div className='ac-mark' aria-hidden='true'>
              <FormOutlined />
            </div>
            <h2>今天，想先聊聊哪段案情？</h2>
            <p>从一段当事人陈述开始，梳理争议经过和需要追问的细节。</p>
          </div>
        )}
        {(messages.length > 0 || pending) && (
          <div className='ac-log' ref={log} role='log' aria-label='对话记录' tabIndex={0}>
            {(pending ? [...messages, pending] : messages).map((message, index) => (
              <article key={index} className={`ac-message ac-${message.role}`}>
                <strong>
                  {message.role === 'user' ? (
                    '你'
                  ) : (
                    <>
                      <MessageOutlined aria-hidden /> 接案助手
                    </>
                  )}
                </strong>
                <p>{message.content}</p>
              </article>
            ))}
            {busy && <div className='ac-pending'>接案助手正在回复…</div>}
          </div>
        )}
        <form
          className='ac-composer'
          onSubmit={(event) => {
            event.preventDefault()
            void send()
          }}
        >
          <label className='ac-sr-only' htmlFor='assistant-chat-input'>
            {messages.length ? '继续追问' : '你的问题'}
          </label>
          <textarea
            ref={editor}
            id='assistant-chat-input'
            value={input}
            readOnly={busy}
            rows={4}
            placeholder={empty ? '输入案情，或从一个问题开始…' : '继续追问，或补充这件事的细节…'}
            onChange={(event) => setInput(event.target.value)}
            aria-describedby='assistant-chat-shortcut'
            onKeyDown={(event) => {
              if (
                event.key === 'Enter' &&
                (event.metaKey || event.ctrlKey) &&
                !event.nativeEvent.isComposing
              ) {
                event.preventDefault()
                void send()
              }
            }}
          />
          <div className='ac-actions'>
            {settings?.configured && <span className='ac-model'>当前模型 · {settings.model}</span>}
            <span id='assistant-chat-shortcut'>Ctrl / ⌘ + Enter 发送</span>
            <button type='submit' disabled={!canSend}>
              {busy ? '生成中…' : '发送消息'} <ArrowUpOutlined aria-hidden />
            </button>
          </div>
        </form>
        <div className='ac-status' role='status'>
          {!session ? (
            '请登录后使用接案助手。'
          ) : !online ? (
            '网络已断开，输入已保留。'
          ) : settingsError ? (
            <>
              {settingsError} <button onClick={readSettings}>重新读取</button>
            </>
          ) : !settings ? (
            '正在读取模型设置…'
          ) : !settings.configured ? (
            <>
              尚未配置个人模型。 <button onClick={onSettings}>前往设置</button>
            </>
          ) : null}
          {limit && <p>{limit}</p>}
          {messages.length > 0 && (
            <button
              type='button'
              disabled={busy}
              onClick={() => {
                setMessages([])
                setNotice('')
                editor.current?.focus()
              }}
            >
              开启新对话
            </button>
          )}
          {notice && <p>{notice}</p>}
        </div>
        {empty && (
          <section className='ac-starters' aria-label='常用起手问题'>
            {starters.map(([Icon, label, prompt]) => (
              <button
                type='button'
                key={label}
                disabled={busy}
                onClick={() => {
                  setInput((text) => (text ? `${text}\n${prompt}` : prompt))
                  editor.current?.focus()
                }}
              >
                <Icon aria-hidden />
                {label}
              </button>
            ))}
          </section>
        )}
        <p className='ac-footnote'>
          离开页面后，对话记录将清空。点击发送，本次发言和本页对话记录会发给你已配置的模型服务。
        </p>
      </div>
    </section>
  )
}
