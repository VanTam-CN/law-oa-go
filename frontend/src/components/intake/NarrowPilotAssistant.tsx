import React from 'react'
import { intakeMemoryOnly } from '@/config/intakePilot'
import { Alert, Button, Checkbox, Input, Radio, Select, Tag } from 'antd'
import { useAppStore } from '@/stores/useAppStore'
import { getToken, getUserInfo } from '@/utils/storage'
import './NarrowPilotAssistant.less'

export interface NarrowPilotSource {
  id: string
  kind: string
  text: string
  turn?: number
  accepted_at?: string
}
export interface NarrowPilotCandidate {
  id: string
  description: string
  sources: NarrowPilotSource[]
  follow_up?: string
}
export interface NarrowPilotLLMConfig {
  base_url: string
  model: string
  api_key: string
}
type ModelSettings = { configured: false } | {
  configured: true
  base_url: string
  model: string
  version: string
}
const settingsPath = '/case-intake-assist/model-settings'
function subscribeStorage(notify: () => void) {
  window.addEventListener('storage', notify)
  return () => window.removeEventListener('storage', notify)
}
type NarrowPilotMode = 'provider' | 'legacy'
type ProviderPreset = 'custom' | 'openai' | 'deepseek'
const PROVIDER_PRESETS: Record<Exclude<ProviderPreset, 'custom'>, { label: string; baseUrl: string }> = {
  openai: { label: 'OpenAI', baseUrl: 'https://api.openai.com/v1' },
  deepseek: { label: 'DeepSeek', baseUrl: 'https://api.deepseek.com' },
}
interface NarrowPilotConversationTurn {
  id: string
  input: string
  mode: NarrowPilotMode
  followUp: string
  candidate: NarrowPilotCandidate | null
}
interface RetryTurn {
  text: string
  mode: NarrowPilotMode
  baseUrl: string
  model: string
  credentialVersion: number
  requestId: string
}
export interface NarrowPilotContextView {
  id: string
  context_version: number
  expires_at: string
  candidate: NarrowPilotCandidate | null
}
export interface NarrowPilotApplySelection {
  context_id: string
  expected_context_version: number
  fields: {
    description: {
      candidate_id: string
      requested_mode: 'candidate_sources'
      reviewed: boolean
    }
  }
}
interface NarrowPilotSavedSource {
  description: string
  sources: NarrowPilotSource[]
  reviewed_by?: string
  reviewed_at?: string
  original_revision?: string
}
interface NarrowPilotSnapshot {
  revision?: string
  source_revision?: string | null
  source?: NarrowPilotSavedSource | null
}
export interface NarrowPilotAssistantProps {
  settingsOnly?: boolean
  onOpenModelSettings?: () => void
  initialMode?: 'provider' | 'legacy'
  intakeId: string
  revision: string
  description: string
  apiRequest: <T>(path: string, options?: RequestInit) => Promise<T>
  onApply: (description: string, selection: NarrowPilotApplySelection) => void
  onInvalidate?: () => void
  // 页面需把未发送对话文字纳入离开保护；仅在输入变化时通知。
  onUnsentInputChange?: (text: string, hasUnappliedContext: boolean) => void
}

const INVALIDATING_CODES = new Set([
  'CONTEXT_STALE',
  'CONTEXT_UNAVAILABLE',
  'CONTEXT_EXPIRING',
  'CONTEXT_BUDGET_EXHAUSTED',
  'INTAKE_DRAFT_REVISION_CONFLICT',
  'ACCESS_SESSION_REQUIRED',
  'OBJECT_ACCESS_DENIED',
  'ASSISTANT_DISABLED',
])
const SESSION_CLEAR_CODES = new Set([
  'ACCESS_SESSION_REQUIRED',
  'OBJECT_ACCESS_DENIED',
  'CONTEXT_EXPIRING',
  'CONTEXT_UNAVAILABLE',
])

function newRequestId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  // crypto.randomUUID 缺失时的 UUID v4 兜底（crypto.getRandomValues 可用则真随机）。
  const bytes =
    typeof crypto !== 'undefined' && crypto.getRandomValues
      ? crypto.getRandomValues(new Uint8Array(16))
      : Uint8Array.from({ length: 16 }, () => Math.floor(Math.random() * 256))
  bytes[6] = (bytes[6] & 0x0f) | 0x40
  bytes[8] = (bytes[8] & 0x3f) | 0x80
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0'))
  return `${hex.slice(0, 4).join('')}-${hex.slice(4, 6).join('')}-${hex.slice(6, 8).join('')}-${hex
    .slice(8, 10)
    .join('')}-${hex.slice(10, 16).join('')}`
}
function errorCodeOf(error: unknown): string {
  return error && typeof error === 'object' && 'code' in error
    ? String((error as { code?: unknown }).code ?? '')
    : ''
}
function errorTextOf(error: unknown): string {
  return error instanceof Error && error.message ? error.message : '操作未完成，输入已保留，请重试'
}
function providerBaseUrlError(value: string): boolean {
  try {
    const parsed = new URL(value.trim())
    return parsed.protocol !== 'https:' || Boolean(parsed.username || parsed.password || parsed.search || parsed.hash)
  } catch {
    return true
  }
}
function providerOrigin(value: string): string | null {
  try {
    const parsed = new URL(value.trim())
    if (parsed.protocol !== 'https:' || parsed.username || parsed.password) return null
    return parsed.origin
  } catch {
    return null
  }
}
function crossesProviderOrigin(previous: string, next: string): boolean {
  if (!previous && !next) return false
  const oldOrigin = providerOrigin(previous)
  const newOrigin = providerOrigin(next)
  return oldOrigin === null || newOrigin === null || oldOrigin !== newOrigin
}
function containsApiKeyLikeText(value: string, apiKey = ''): boolean {
  return Boolean(apiKey && value.includes(apiKey))
}
function misplacedApiKey(config: NarrowPilotLLMConfig): boolean {
  if (containsApiKeyLikeText(config.base_url, config.api_key) || containsApiKeyLikeText(config.model, config.api_key)) return true
  try {
    const url = new URL(config.base_url.trim())
    const decodedPath = decodeURIComponent(url.pathname)
    return Boolean(config.api_key && (decodedPath.includes(config.api_key) || url.pathname.includes(encodeURIComponent(config.api_key))))
  } catch {
    return false
  }
}
function providerFailureMessage(error: unknown): string {
  const code = errorCodeOf(error).toUpperCase()
  if (code === 'TURN_IN_PROGRESS') return '上一轮仍在处理，请稍后重试。已保留本次会话和重试键。'
  if (['LLM_API_KEY_INVALID', 'MODEL_API_KEY_INVALID', 'PROVIDER_AUTH_FAILED', 'UPSTREAM_UNAUTHORIZED', 'UPSTREAM_AUTH_FAILED', 'LLM_AUTHENTICATION_FAILED'].includes(code)) {
    return '提供方拒绝了 API Key。请在当前页面重新填写该提供方的 Key，再测试或重试。'
  }
  if (['LLM_MODEL_UNAVAILABLE', 'MODEL_UNAVAILABLE', 'MODEL_NOT_FOUND', 'UPSTREAM_MODEL_NOT_FOUND', 'MODEL_NOT_SUPPORTED'].includes(code)) {
    return '提供方未找到此模型或当前账号无权使用。请核对模型名和该账号的模型权限。'
  }
  if (['LLM_NETWORK_ERROR', 'MODEL_NETWORK_ERROR', 'UPSTREAM_TIMEOUT', 'UPSTREAM_UNAVAILABLE', 'PROVIDER_CONNECTION_FAILED', 'PROVIDER_NETWORK_ERROR', 'MODEL_TIMEOUT'].includes(code)) {
    return '暂时无法连接模型提供方。请检查网络、代理或服务状态后重试；本轮原文仍保留。'
  }
  if (['LLM_BASE_URL_INVALID', 'MODEL_BASE_URL_INVALID', 'PROVIDER_URL_INVALID', 'INVALID_BASE_URL', 'INVALID_PROVIDER_URL'].includes(code)) {
    return '提供方地址无效或无法访问。请检查 Base URL 后重试；修改地址会清除旧 Key。'
  }
  if (code === 'LLM_ORIGIN_MISMATCH') return '本次会话绑定了其他提供方地址。请切换为新会话后重试；旧会话内容不会转发。'
  if (code === 'LLM_SENSITIVE_CONTENT_REJECTED') return '检测到 API Key 可能误贴在地址、模型名或原话中；已阻止本次发送，请移除后重试。'
  if (code === 'LLM_RATE_LIMITED') return '提供方请求过于频繁。请稍后重试；本轮原话仍保留。'
  if (code === 'LLM_RESPONSE_INVALID') return '提供方返回格式无法用于摘要。原话仍保留，请核对模型名或稍后重试。'
  return '模型请求未完成，原始错误已隐藏。本轮原文仍保留；请检查目标地址、模型名和 Key 后重试。'
}

function SourceList({ items }: { items: NarrowPilotSource[] }) {
  const lawyerSources = items.filter((item) => item.kind === 'user_input')
  return (
    <ul style={{ margin: '4px 0', paddingLeft: 20 }}>
      {lawyerSources.map((item) => (
        <li key={item.id}>
          <Tag>{item.turn ? `第 ${item.turn} 轮录入原句` : '本次录入原句'}</Tag>
          <span>{item.text}</span>
        </li>
      ))}
    </ul>
  )
}

export function NarrowPilotAssistant({
  settingsOnly = false,
  onOpenModelSettings,
  initialMode = 'legacy',
  intakeId,
  revision,
  description,
  apiRequest,
  onApply,
  onInvalidate,
  onUnsentInputChange,
}: NarrowPilotAssistantProps) {
  const currentUserId = useAppStore((state) => state.user?.id ?? null)
  const isAuthenticated = useAppStore((state) => state.isAuthenticated)
  const managed = settingsOnly || Boolean(onOpenModelSettings)
  const providerOnly = managed && initialMode === 'provider'
  const token = React.useSyncExternalStore(subscribeStorage, () => managed ? getToken() : null)
  const sameSession = () => !managed || Boolean(token && token === getToken() &&
    useAppStore.getState().isAuthenticated && currentUserId != null && useAppStore.getState().user?.id === currentUserId && getUserInfo()?.id === currentUserId)
  // A monotonic epoch also rejects late responses after switching away and back.
  const scope = `${currentUserId ?? ''}|${isAuthenticated ? 'signed-in' : 'signed-out'}|${intakeId}|${revision}`
  const scopeRef = React.useRef(scope)
  const requestEpochRef = React.useRef(0)
  const tokenRef = React.useRef(token)
  if (scopeRef.current !== scope || tokenRef.current !== token) {
    scopeRef.current = scope
    tokenRef.current = token
    requestEpochRef.current++
  }
  const [enabled, setEnabled] = React.useState(false)
  const [snapshot, setSnapshot] = React.useState<NarrowPilotSnapshot | null>(null)
  const [ctx, setCtx] = React.useState<NarrowPilotContextView | null>(null)
  const ctxRef = React.useRef(ctx)
  ctxRef.current = ctx
  const storeContext = (next: NarrowPilotContextView | null) => {
    ctxRef.current = next
    setCtx(next)
  }
  const [input, setInput] = React.useState('')
  const [reviewed, setReviewed] = React.useState(false)
  const [busy, setBusy] = React.useState(false)
  const [error, setError] = React.useState('')
  const [appliedHint, setAppliedHint] = React.useState('')
  const [mode, setMode] = React.useState<NarrowPilotMode>(initialMode)
  const [providerPreset, setProviderPreset] = React.useState<ProviderPreset>('custom')
  const [llm, setLlm] = React.useState<NarrowPilotLLMConfig>({ base_url: '', model: '', api_key: '' })
  const llmRef = React.useRef(llm)
  llmRef.current = llm
  const [modelTestBusy, setModelTestBusy] = React.useState(false)
  const [modelTestState, setModelTestState] = React.useState<'idle' | 'success' | 'failure'>('idle')
  const [modelTestFailure, setModelTestFailure] = React.useState('')
  const modelTestEpochRef = React.useRef(0)
  const modelTestAbortRef = React.useRef<AbortController | null>(null)
  const turnAbortRef = React.useRef<AbortController | null>(null)
  const credentialVersionRef = React.useRef(0)
  const retryTurnRef = React.useRef<RetryTurn | null>(null)
  const [conversation, setConversation] = React.useState<NarrowPilotConversationTurn[]>([])
  const hasUnappliedContext = Boolean(ctx && !appliedHint)
  React.useEffect(() => {
    onUnsentInputChange?.(input, hasUnappliedContext)
  }, [input, hasUnappliedContext, onUnsentInputChange])
  const [stalePair, setStalePair] = React.useState<{
    candidate: NarrowPilotCandidate
    pageText: string
  } | null>(null)
  // 基线：当前候选生成那一刻的页面摘要；人工修改（含清空）后应用前必须重新对比。
  const baselineRef = React.useRef<{ version: number; candidateId: string; description: string } | null>(null)
  const descriptionRef = React.useRef(description)
  descriptionRef.current = description
  const aliveRef = React.useRef(true)
  const unsentChangeRef = React.useRef(onUnsentInputChange)
  unsentChangeRef.current = onUnsentInputChange
  const invalidateRef = React.useRef(onInvalidate)
  invalidateRef.current = onInvalidate
  const clearSensitiveSessionRef = React.useRef<(message?: string) => void>(() => {})
  React.useEffect(() => {
    aliveRef.current = true
    return () => {
      aliveRef.current = false
      requestEpochRef.current++
      modelTestEpochRef.current++
      modelTestAbortRef.current?.abort()
      turnAbortRef.current?.abort()
      retryTurnRef.current = null
      llmRef.current = { base_url: '', model: '', api_key: '' }
    }
  }, [])
  React.useEffect(() => {
    if (!ctx) return
    const timer = window.setTimeout(() => {
      clearSensitiveSessionRef.current('本次会话已过期；模型 Key、对话和未发送内容已清除。请重新开始整理。')
    }, Math.max(0, Date.parse(ctx.expires_at) - Date.now()))
    return () => window.clearTimeout(timer)
  }, [ctx?.id, ctx?.expires_at])

  const clearSensitiveSession = (message?: string) => {
    requestEpochRef.current++
    modelTestEpochRef.current++
    modelTestAbortRef.current?.abort()
    turnAbortRef.current?.abort()
    modelTestAbortRef.current = null
    turnAbortRef.current = null
    credentialVersionRef.current++
    retryTurnRef.current = null
    const emptyLlm = { base_url: '', model: '', api_key: '' }
    llmRef.current = emptyLlm
    setLlm(emptyLlm)
    setProviderPreset('custom')
    setModelTestBusy(false)
    setModelTestState('idle')
    setModelTestFailure('')
    setMode(initialMode)
    setConversation([])
    setInput('')
    storeContext(null)
    setReviewed(false)
    setStalePair(null)
    setAppliedHint('')
    setBusy(false)
    baselineRef.current = null
    setError(message || '')
    invalidateRef.current?.()
    unsentChangeRef.current?.('', false)
  }
  clearSensitiveSessionRef.current = clearSensitiveSession

  const clearConversationForProviderSwitch = () => {
    requestEpochRef.current++
    turnAbortRef.current?.abort()
    turnAbortRef.current = null
    retryTurnRef.current = null
    setBusy(false)
    setConversation([])
    setInput('')
    storeContext(null)
    setReviewed(false)
    setStalePair(null)
    setAppliedHint('')
    baselineRef.current = null
    invalidateRef.current?.()
    unsentChangeRef.current?.('', false)
  }

  const [settingsNotice, setSettingsNotice] = React.useState('')
  const [savedSettings, setSavedSettings] = React.useState<ModelSettings | null>(null)
  const [settingsBusy, setSettingsBusy] = React.useState(false)
  const settingsEpoch = React.useRef(0)
  const [capabilityError, setCapabilityError] = React.useState(false)

  const settingsChanged = () => {
    clearSensitiveSession()
    setMode(mode)
    setSavedSettings(null)
    setSettingsNotice(settingsOnly ? '模型配置已变更，请重新加载配置并核对后再继续。' : '模型配置已变更，旧对话已清除。请重新加载配置并核对后再继续。')
  }
  const requestSettings = async (method: 'GET' | 'PUT' | 'DELETE') => {
    if (!sameSession() || (method !== 'GET' && !savedSettings)) return
    const epoch = ++settingsEpoch.current
    const current = () => epoch === settingsEpoch.current && aliveRef.current && sameSession()
    const expectedVersion = savedSettings?.configured ? savedSettings.version : ''
    setSettingsBusy(true)
    setSettingsNotice('')
    try {
      const data = await apiRequest<ModelSettings>(settingsPath, {
        method,
        ...(method === 'GET' ? {} : { body: JSON.stringify({
          ...(method === 'PUT' ? llmRef.current : {}), expected_version: expectedVersion,
        }) }),
      })
      if (!current()) return
      if (typeof data?.configured !== 'boolean' || (data.configured && (
        typeof data.version !== 'string' || !data.version.trim() || typeof data.model !== 'string' ||
        !data.model.trim() || typeof data.base_url !== 'string' || providerBaseUrlError(data.base_url)
      )) || (method === 'PUT' && !data.configured) || (method === 'DELETE' && data.configured)) throw new Error()
      const settings: ModelSettings = data.configured
        ? { configured: true, base_url: data.base_url, model: data.model, version: data.version }
        : { configured: false }
      setSavedSettings(settings)
      if (settingsOnly) {
        const fields = { base_url: settings.configured ? settings.base_url : '', model: settings.configured ? settings.model : '', api_key: '' }
        llmRef.current = fields
        setLlm(fields)
        setProviderPreset('custom')
        setModelTestState('idle')
        setModelTestFailure('')
      }
      if (method !== 'GET') setSettingsNotice(method === 'PUT' ? '个人模型设置已保存。' : '个人模型配置已删除。')
    } catch (error) {
      if (!current()) return
      if (errorCodeOf(error) === 'MODEL_SETTINGS_CHANGED' || (error as { status?: number })?.status === 409) {
        settingsChanged()
      } else {
        clearSensitiveSession()
        setSavedSettings(null)
        setSettingsNotice('无法确认个人模型配置，请重新加载配置。')
      }
    } finally {
      if (current()) setSettingsBusy(false)
    }
  }

  React.useLayoutEffect(() => {
    let cancelled = false
    clearSensitiveSession()
    settingsEpoch.current++
    setSavedSettings(null)
    setSettingsBusy(false)
    setCapabilityError(false)
    setSettingsNotice('')
    setBusy(false)
    setSnapshot(null)
    setEnabled(false)
    storeContext(null)
    if (!intakeMemoryOnly) setInput('')
    setReviewed(false)
    setError('')
    setAppliedHint('')
    setStalePair(null)
    baselineRef.current = null
    if (managed && !sameSession()) return
    if ((!intakeId || !revision) && !settingsOnly) return
    apiRequest<{ enabled: boolean }>('/case-intake-assist/capabilities')
      .then((data) => {
        if (cancelled || !sameSession()) return
        setEnabled(data?.enabled === true)
        if (!data?.enabled) {
          clearSensitiveSession()
        } else if (managed) {
          void requestSettings('GET')
        }
      })
      .catch(() => {
        if (!cancelled && sameSession()) { setCapabilityError(true); setEnabled(false); clearSensitiveSession() }
      })
    if (!intakeId || !revision) return () => { cancelled = true }
    apiRequest<NarrowPilotSnapshot>(`/case-intakes/${intakeId}/source-snapshots/${revision}`)
      .then((data) => {
        if (!cancelled && sameSession()) setSnapshot(data ?? null)
      })
      .catch(() => {
        if (!cancelled && sameSession()) setSnapshot(null)
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [scope, initialMode, token, managed, settingsOnly])

  const invalidateCandidate = (text: string, notifyParent: boolean) => {
    storeContext(null)
    setReviewed(false)
    setStalePair(null)
    setAppliedHint('')
    baselineRef.current = null
    setError(text)
    if (notifyParent) onInvalidate?.()
  }
  const clearDeniedContent = (error: unknown) => {
    if (SESSION_CLEAR_CODES.has(errorCodeOf(error))) {
      setSavedSettings(null)
      setSnapshot(null)
      setEnabled(false)
      const code = errorCodeOf(error)
      clearSensitiveSession(code === 'CONTEXT_EXPIRING' || code === 'CONTEXT_UNAVAILABLE'
        ? '本次会话已过期或不可用；模型 Key、对话和未发送内容已清除。请重新开始整理。'
        : '当前账号已失去此草稿的访问权限。模型 Key、对话和未发送内容已清除。')
    }
  }

  const updateLlm = (next: Partial<NarrowPilotLLMConfig>) => {
    setSettingsNotice('')
    const current = llmRef.current
    const baseUrlChanged = next.base_url !== undefined && next.base_url !== current.base_url
    const keyChanged = next.api_key !== undefined && next.api_key !== current.api_key
    const updated = {
      ...current,
      ...next,
      ...(baseUrlChanged ? { model: '', api_key: '' } : {}),
    }
    if (baseUrlChanged || keyChanged) {
      credentialVersionRef.current++
      retryTurnRef.current = null
    }
    const hasPriorSession = Boolean(conversation.length || ctxRef.current || input || retryTurnRef.current)
    const crossedOriginWithSession = Boolean(baseUrlChanged && current.base_url &&
      crossesProviderOrigin(current.base_url, String(next.base_url ?? '')) && hasPriorSession)
    if (crossedOriginWithSession) {
      clearConversationForProviderSwitch()
      setError('提供方地址已跨 origin；本次会话、轮次、未发送原话、候选和旧 Key 已清除。已写入案情摘要保留。')
    }
    modelTestEpochRef.current++
    modelTestAbortRef.current?.abort()
    modelTestAbortRef.current = null
    setModelTestBusy(false)
    llmRef.current = updated
    setLlm(updated)
    setModelTestState('idle')
    setModelTestFailure('')
    if (baseUrlChanged) setProviderPreset('custom')
    if ((baseUrlChanged || keyChanged || next.model !== undefined) && !crossedOriginWithSession) setError('')
  }

  const selectProviderPreset = (preset: ProviderPreset) => {
    setSettingsNotice('')
    if (preset === providerPreset) return
    const hadPreviousState = Boolean(llmRef.current.base_url || llmRef.current.model || llmRef.current.api_key ||
      modelTestState !== 'idle' || conversation.length || ctxRef.current || input || retryTurnRef.current)
    if (hadPreviousState) clearConversationForProviderSwitch()
    credentialVersionRef.current++
    retryTurnRef.current = null
    modelTestEpochRef.current++
    modelTestAbortRef.current?.abort()
    modelTestAbortRef.current = null
    setModelTestBusy(false)
    setModelTestState('idle')
    setModelTestFailure('')
    setProviderPreset(preset)
    setProviderPreset(preset)
    const updated = {
      base_url: preset === 'custom' ? '' : PROVIDER_PRESETS[preset].baseUrl,
      model: '',
      api_key: '',
    }
    llmRef.current = updated
    setLlm(updated)
    setError(hadPreviousState ? '提供方已切换；旧 Key、连接状态和本次对话已清除。已写入案情摘要保留。' : '')
  }

  const testModelConnection = async () => {
    const config = { ...llmRef.current }
    if (!sameSession()) return
    const version = canTestSaved && savedSettings?.configured ? savedSettings.version : undefined
    if (!version && (!config.base_url.trim() || !config.model.trim() || !config.api_key)) {
      setModelTestState('failure')
      setModelTestFailure('请填写提供方地址、模型名和 API Key。')
      return
    }
    if (providerBaseUrlError(config.base_url)) {
      setModelTestState('failure')
      setModelTestFailure('地址无效。请输入 HTTPS Base URL，且不要在地址中嵌入账号、密码、查询参数或片段。')
      return
    }
    if (misplacedApiKey(config)) {
      setModelTestState('failure')
      setModelTestFailure('疑似把 API Key 粘贴在 Base URL 或模型名中；已阻止发送。请只将 Key 填入密码框。')
      return
    }
    const epoch = ++modelTestEpochRef.current
    const controller = new AbortController()
    modelTestAbortRef.current?.abort()
    modelTestAbortRef.current = controller
    setModelTestBusy(true)
    setModelTestState('idle')
    setModelTestFailure('')
    try {
      await apiRequest('/case-intake-assist/model-test', {
        method: 'POST',
        body: JSON.stringify(version ? { saved_model_version: version } : { llm: config }),
        signal: controller.signal,
      })
      if (aliveRef.current && sameSession() && modelTestEpochRef.current === epoch) setModelTestState('success')
    } catch (error) {
      if (aliveRef.current && sameSession() && modelTestEpochRef.current === epoch) {
        if (version && errorCodeOf(error) === 'MODEL_SETTINGS_CHANGED') { settingsChanged(); return }
        if (SESSION_CLEAR_CODES.has(errorCodeOf(error))) {
          setSavedSettings(null)
          setSnapshot(null)
          setEnabled(false)
          clearSensitiveSession('当前会话已失权或过期；模型 Key、对话和未发送内容已清除。')
          return
        }
        setModelTestState('failure')
        setModelTestFailure(providerFailureMessage(error))
      }
    } finally {
      if (aliveRef.current && sameSession() && modelTestEpochRef.current === epoch) {
        setModelTestBusy(false)
        modelTestAbortRef.current = null
      }
    }
  }

  const sendTurn = async () => {
    // 仅判空用 trim；原句原样提交，服务端 Stub 逐字保存为可核对来源。
    const hasText = input.trim().length > 0
    if (!hasText || !intakeId || !revision || busy || !enabled || !sameSession()) return
    const sentText = input
    const sentMode = mode
    const savedVersion = managed && sentMode === 'provider' && savedSettings?.configured ? savedSettings.version : undefined
    if (managed && sentMode === 'provider' && !savedVersion) return
    const sentLlm = !managed && sentMode === 'provider' ? { ...llmRef.current } : null
    if (containsApiKeyLikeText(sentText, llmRef.current.api_key)) {
      setError('输入中检测到疑似 API Key；已阻止发送。请移除密钥后再试，密钥只应放在密码框。')
      return
    }
    if (sentLlm && (!sentLlm.base_url.trim() || !sentLlm.model.trim() || !sentLlm.api_key)) {
      setError('请先填写 Base URL、模型名和 API Key，再发送本轮内容。')
      return
    }
    if (sentLlm && providerBaseUrlError(sentLlm.base_url)) {
      setError('提供方地址格式无效。请修正 Base URL 后重试；地址变化会清除旧 Key。')
      return
    }
    if (sentLlm && misplacedApiKey(sentLlm)) {
      setError('疑似把 API Key 粘贴在 Base URL 或模型名中；已阻止发送。请只将 Key 填入密码框。')
      return
    }
    const retry = retryTurnRef.current
    const retryMatches = Boolean(retry && retry.text === sentText && retry.mode === sentMode &&
      retry.baseUrl === (sentLlm?.base_url || '') && retry.model === (sentLlm?.model || '') &&
      retry.credentialVersion === credentialVersionRef.current)
    const requestId = retryMatches && retry ? retry.requestId : newRequestId()
    const epoch = ++requestEpochRef.current
    const stillCurrent = () => aliveRef.current && sameSession() && requestEpochRef.current === epoch
    const controller = new AbortController()
    turnAbortRef.current?.abort()
    turnAbortRef.current = controller
    // 新输入一旦发出即保守失效旧选择：即便请求失败、状态不明，
    // 旧 selection 也不能再随保存提交；表单文字保持不动。
    onInvalidate?.()
    const currentContext = ctxRef.current
    if (currentContext) storeContext({ ...currentContext, candidate: null })
    setReviewed(false)
    setBusy(true)
    setError('')
    setAppliedHint('')
    const pageDescription = description
    try {
      const current = ctxRef.current
      const view = current
        ? current
        : await apiRequest<NarrowPilotContextView>('/case-intake-assist/contexts', {
            method: 'POST',
            body: JSON.stringify({ intake_id: intakeId, expected_revision: revision }),
            signal: controller.signal,
          })
      if (!stillCurrent()) return
      if (!current) storeContext(view)
      const updated = await apiRequest<NarrowPilotContextView>(
        `/case-intake-assist/contexts/${view.id}/turns`,
        {
          method: 'POST',
          body: JSON.stringify({
            request_id: requestId,
            expected_context_version: view.context_version,
            text: sentText,
            ...(savedVersion ? { saved_model_version: savedVersion } : sentLlm ? { llm: sentLlm } : {}),
          }),
          signal: controller.signal,
        },
      )
      if (!stillCurrent()) return
      if (!updated.candidate) throw new Error('NP_ASSISTANT_CANDIDATE_MISSING')
      storeContext(updated)
      setConversation((currentTurns) => [...currentTurns, {
        id: newRequestId(),
        input: sentText,
        mode: sentMode,
        followUp: updated.candidate?.follow_up || '',
        candidate: updated.candidate,
      }])
      retryTurnRef.current = null
      setInput(current => current === sentText ? '' : current)
      if (updated.candidate) {
        baselineRef.current = {
          version: updated.context_version,
          candidateId: updated.candidate.id,
          description: pageDescription,
        }
        setReviewed(false)
        setStalePair(null)
      }
    } catch (turnError) {
      if (!stillCurrent()) return
      retryTurnRef.current = {
        text: sentText,
        mode: sentMode,
        baseUrl: sentLlm?.base_url || '',
        model: sentLlm?.model || '',
        credentialVersion: credentialVersionRef.current,
        requestId,
      }
      if (savedVersion && errorCodeOf(turnError) === 'MODEL_SETTINGS_CHANGED') {
        settingsChanged()
        return
      }
      if (SESSION_CLEAR_CODES.has(errorCodeOf(turnError))) {
        clearDeniedContent(turnError)
      } else if (INVALIDATING_CODES.has(errorCodeOf(turnError))) {
        invalidateCandidate('整理上下文或草稿版本已失效，请核对当前草稿后重新开始', true)
      } else {
        setError(turnError instanceof Error && turnError.message === 'NP_ASSISTANT_CANDIDATE_MISSING'
          ? '本轮未返回摘要候选；原话仍保留，未将原文当作成功结果。请检查后重试。'
          : sentMode === 'provider'
            ? providerFailureMessage(turnError)
          : errorTextOf(turnError))
      }
    } finally {
      if (stillCurrent()) {
        setBusy(false)
        turnAbortRef.current = null
      }
    }
  }

  const confirmApply = (candidate: NarrowPilotCandidate) => {
    const baseline = baselineRef.current
    const context = ctx
    if (!baseline || !context) return
    setStalePair(null)
    baselineRef.current = { ...baseline, description: candidate.description }
    setAppliedHint('候选已写入表单摘要；请用原“保存草稿”按钮保存，来源才会随保存写入服务器')
    onApply(candidate.description, {
      context_id: context.id,
      expected_context_version: baseline.version,
      fields: {
        description: {
          candidate_id: candidate.id,
          requested_mode: 'candidate_sources',
          reviewed: true,
        },
      },
    })
  }

  const requestApply = async (force = false) => {
    const context = ctx
    const candidate = context?.candidate
    const baseline = baselineRef.current
    if (!context || !candidate || !baseline || !reviewed || busy || !sameSession()) return
    const epoch = ++requestEpochRef.current
    const stillCurrent = () => aliveRef.current && sameSession() && requestEpochRef.current === epoch
    setBusy(true)
    setError('')
    try {
      const view = await apiRequest<NarrowPilotContextView>(`/case-intake-assist/contexts/${context.id}`)
      if (!stillCurrent()) return
      storeContext(view)
      const current = view.candidate
      if (!current || view.context_version !== baseline.version || current.id !== baseline.candidateId) {
        invalidateCandidate('候选已失效（已有新输入或上下文变化），请重新生成并核对来源', true)
        return
      }
      // await 期间人工可能又改了摘要：一律读 ref 里的最新页面值，
      // 不用闭包里的旧值，避免覆盖用户在等待期间输入的文字。
      const latestPage = descriptionRef.current
      if (force) {
        // 覆盖确认打开后页面又变了：回到对比界面重新确认，不能按旧差异直接覆盖。
        if (stalePair && latestPage !== stalePair.pageText) {
          setStalePair({ candidate: current, pageText: latestPage })
          return
        }
      } else if (latestPage !== baseline.description) {
        setStalePair({ candidate: current, pageText: latestPage })
        return
      }
      confirmApply(current)
    } catch (applyError) {
      if (!stillCurrent()) return
      clearDeniedContent(applyError)
      if (INVALIDATING_CODES.has(errorCodeOf(applyError)) || errorCodeOf(applyError) === 'SOURCE_SELECTION_STALE') {
        invalidateCandidate('整理上下文已失效，请重新生成候选', true)
      } else {
        setError(errorTextOf(applyError))
      }
    } finally {
      if (stillCurrent()) setBusy(false)
    }
  }

  const candidate = ctx?.candidate ?? null
  const baseline = baselineRef.current
  const pageChanged = Boolean(candidate && baseline && description !== baseline.description)
  // 来源读取不依赖助手开关：白名单未启用时仍展示已保存来源供重开核对。
  const saved = snapshot?.source ?? null
  const showAssistant = Boolean(intakeId && revision)
  const llmReady = Boolean(llm.base_url.trim() && llm.model.trim() && llm.api_key.trim() &&
    !providerBaseUrlError(llm.base_url) && !misplacedApiKey(llm))

  const canTestSaved = settingsOnly && savedSettings?.configured === true && !llm.api_key &&
    llm.base_url === savedSettings.base_url && llm.model === savedSettings.model
  const providerReady = managed ? savedSettings?.configured === true : llmReady
  const targetUrl = managed ? (savedSettings?.configured ? savedSettings.base_url : '') : llm.base_url
  const settingsStatus = settingsNotice || (settingsBusy ? '正在读取或更新个人模型配置…' :
    savedSettings?.configured ? `当前模型 · ${savedSettings.model}` : savedSettings ? '尚未配置个人模型' : '')
  const settingsFeedback = <>
    {settingsStatus && <p role='status'>{settingsStatus}</p>}
    {enabled && !settingsBusy && !savedSettings && settingsNotice && <Button aria-label='重新加载配置' onClick={() => void requestSettings('GET')}>重新加载配置</Button>}
  </>

  const modelSettings = (
    <section className='np-assistant__model' aria-label='模型设置'>
      <div className='np-assistant__model-heading'>
        <div>
          <strong>模型连接设置</strong>
          <p>{settingsOnly ? '设置保存在当前账号，重新登录后仍可使用。更换地址、模型或密钥时请填写新 Key。' : '本次连接使用当前页面输入的 Key。'}</p>
        </div>
        <Tag>OpenAI 兼容接口</Tag>
      </div>
      <div className='np-assistant__preset'>
        <label htmlFor='np-assist-preset'>提供方预设</label>
        <Select
          id='np-assist-preset'
          aria-label='选择兼容提供方'
          value={providerPreset}
          disabled={busy || modelTestBusy || settingsBusy}
          onChange={(value: ProviderPreset) => selectProviderPreset(value)}
          options={[
            { value: 'custom', label: '自定义 OpenAI 兼容服务（HTTPS）' },
            { value: 'openai', label: 'OpenAI' },
            { value: 'deepseek', label: 'DeepSeek' },
          ]}
        />
      </div>
      <div className='np-assistant__model-fields'>
        <div>
          <label htmlFor='np-assist-base-url'>Base URL</label>
          <Input
            id='np-assist-base-url'
            aria-label='模型 Base URL'
            value={llm.base_url}
            autoComplete='url'
            placeholder='https://api.example.com/v1'
            disabled={busy || modelTestBusy || settingsBusy}
            onChange={(event) => updateLlm({ base_url: event.target.value })}
          />
        </div>
        <div>
          <label htmlFor='np-assist-model'>模型名</label>
          <Input
            id='np-assist-model'
            aria-label='模型名'
            value={llm.model}
            autoComplete='off'
            placeholder='例如：模型提供方给出的名称'
            disabled={busy || modelTestBusy || settingsBusy}
            onChange={(event) => updateLlm({ model: event.target.value })}
          />
        </div>
        <div className='np-assistant__api-key'>
          <label htmlFor='np-assist-api-key'>API Key</label>
          <Input.Password
            id='np-assist-api-key'
            aria-label='模型 API Key'
            value={llm.api_key}
            autoComplete='new-password'
            visibilityToggle={false}
            disabled={busy || modelTestBusy || settingsBusy}
            onChange={(event) => updateLlm({ api_key: event.target.value })}
          />
        </div>
      </div>
      <div className='np-assistant__model-actions'>
        <Button onClick={() => void testModelConnection()} loading={modelTestBusy} aria-label='测试连接' disabled={(!llmReady && !canTestSaved) || busy || settingsBusy}>
          测试连接
        </Button>
        {modelTestState === 'success' && <span role='status' className='np-assistant__success'>连接测试通过。</span>}
        {modelTestState === 'failure' && <span role='alert' className='np-assistant__failure'>{modelTestFailure || '连接测试失败。请核对 URL、模型名和 Key 后重试。'}</span>}
      </div>
      <p className='np-assistant__privacy'>连接测试只发送模型设置，不发送案情内容。对话时，本次会话历轮原话和上轮追问会由后端发送到当前目标提供方；事实来源仍只认律师原话，模型回应与追问不作为事实来源。</p>
      <p className='np-assistant__privacy'>只接受 HTTPS Base URL。通义、智谱、OpenAI 和 DeepSeek 已支持；其他网关域名需先加入服务端允许名单。更换地址会清除 Key 和测试状态；跨 origin 或切换预设会清空本次对话、轮次、候选与未发送原话。已应用到表单的摘要保留。</p>
      {misplacedApiKey(llm) && <Alert type='warning' showIcon message='疑似 API Key 被粘贴到了 Base URL 或模型名；已阻止出站。请将 Key 移至密码框。' />}
    </section>
  )

  if (settingsOnly) {
    return enabled ? <section className='np-assistant'>
      {settingsFeedback}
      {savedSettings && <>{modelSettings}
        <div>
          <Button type='primary' aria-label='保存模型设置' disabled={!llmReady || settingsBusy || modelTestBusy} onClick={() => void requestSettings('PUT')}>保存模型设置</Button>
          <Button aria-label='删除模型配置' disabled={!savedSettings.configured || settingsBusy || modelTestBusy} onClick={() => void requestSettings('DELETE')}>删除模型配置</Button>
        </div>
      </>}
    </section> : <p role='status'>{error || (capabilityError ? '无法读取接案助手权限，请刷新重试。' : '模型设置仅向已开通接案助手的账号显示。')}</p>
  }

  return (
    <section className='np-assistant' aria-label='窄版摘要助手'>
      <header className='np-assistant__header'>
        <div>
          <h3>案情摘要对话</h3>
          <p>逐轮保留原话、回应、摘要候选和来源；选择应用前请人工核对。</p>
        </div>
        {ctx && <Tag color='blue'>本次整理有效至 {new Date(ctx.expires_at).toLocaleTimeString()}</Tag>}
      </header>
      {saved ? (
        <div className='np-assistant__saved'>
          <strong>已保存摘要来源</strong>
          {saved.description !== description && <Alert type='info' message='当前表单摘要已变化；以下仅为已保存版本的出处，不代表当前输入仍有自动来源关联。' />}
          <p style={{ margin: '4px 0' }}>{saved.description}</p>
          <SourceList items={saved.sources.filter((source) => source.kind === 'user_input')} />
          {saved.reviewed_by && (
            <p style={{ margin: '4px 0', color: '#666' }}>
              核对人：{saved.reviewed_by}
              {saved.reviewed_at ? `（${saved.reviewed_at}）` : ''}
            </p>
          )}
        </div>
      ) : (
        snapshot && <p style={{ margin: '4px 0', color: '#999' }}>当前版本尚无已保存来源</p>
      )}
      {showAssistant ? (
        <>
          {!providerOnly && <div className='np-assistant__mode'>
            <span className='np-assistant__eyebrow'>整理方式</span>
            <Radio.Group
              aria-label='整理方式'
              value={mode}
              onChange={(event) => {
                const nextMode = event.target.value as NarrowPilotMode
                if (nextMode !== mode) {
                  clearSensitiveSession('整理方式已切换；本次对话、Key、重试和未发送原话已清除，已应用到表单的摘要保留。')
                }
                setMode(nextMode)
              }}
              disabled={busy || modelTestBusy || settingsBusy}
            >
              <Radio value='provider'>OpenAI 兼容模型</Radio>
              <Radio value='legacy'>旧版内置整理模式</Radio>
            </Radio.Group>
          </div>}

          {mode === 'provider' ? (onOpenModelSettings ? <div className='np-assistant__model-actions'>{settingsFeedback}<Button onClick={onOpenModelSettings}>前往系统设置</Button></div> : modelSettings) : (
            <Alert
              className='np-assistant__legacy-note'
              type='info'
              showIcon
              message='旧版内置整理模式'
              description='不使用 OpenAI 兼容模型，也不发送模型设置；本轮仍会保留原话、摘要候选和可核对来源。'
            />
          )}

          {!enabled && <Alert type='warning' showIcon message={capabilityError ? '无法读取接案助手权限，请刷新重试。' : '当前账号暂未启用摘要整理；启用后可开始对话。'} />}
          {error && <Alert type='warning' message={error} showIcon />}

          {conversation.length > 1 && (
            <div className='np-assistant__conversation' aria-label='本次对话记录'>
              {conversation.slice(0, -1).map((turn, index) => (
                <article className='np-assistant__turn' key={turn.id}>
                  <div className='np-assistant__turn-heading'>
                    <strong>第 {index + 1} 轮</strong>
                    <Tag>{turn.mode === 'provider' ? 'OpenAI 兼容模型' : '旧版内置整理'}</Tag>
                  </div>
                  <div className='np-assistant__message np-assistant__message--lawyer'>
                    <span>律师原话</span>
                    <p>{turn.input}</p>
                  </div>
                  <div className='np-assistant__message np-assistant__message--assistant'>
                    <span>{turn.mode === 'provider' ? '模型回应' : '旧版模式回应'}</span>
                    <p>{turn.followUp || (turn.mode === 'provider' ? '本轮未返回追问；请对照候选摘要和来源核实。' : '旧版内置整理已返回本轮结果。')}</p>
                  </div>
                  {turn.candidate && (
                    <div className='np-assistant__turn-candidate'>
                      <strong>本轮摘要候选</strong>
                      <p>{turn.candidate.description}</p>
                      <strong>本轮律师原话来源（{turn.candidate.sources.filter((source) => source.kind === 'user_input').length} 条）</strong>
                      <SourceList items={turn.candidate.sources} />
                    </div>
                  )}
                </article>
              ))}
            </div>
          )}

          <div className='np-assistant__composer'>
            {mode === 'provider' && (
              <div className='np-assistant__target' aria-live='polite'>
                <strong>本次对话的历轮原话将发送至</strong>
                <code>{providerOrigin(targetUrl) || '请先填写有效的 HTTPS Base URL'}</code>
                <span>此处只显示规范化 origin；连接测试不发送案情内容，来源只标记律师原话。</span>
              </div>
            )}
            {conversation.length > 0 && mode === 'provider' && (
              <Alert
                className='np-assistant__correction-tip'
                type='info'
                showIcon
                message={`第 ${conversation.length + 1} 轮：补充 / 更正`}
                description='本轮会结合本次会话此前的原话和上轮追问；每轮原话分别展示，只有律师原话作为事实来源。'
              />
            )}
            <label htmlFor='np-assist-input'>{conversation.length ? `第 ${conversation.length + 1} 轮补充或更正` : '补充或更正案情'}</label>
            <Input.TextArea
              id='np-assist-input'
              aria-label='摘要对话输入'
              rows={3}
              value={input}
              onChange={(event) => setInput(event.target.value)}
              placeholder={conversation.length ? '继续补充事实或更正前文；例如“是”或“下周三”也会结合本次会话追问理解' : '输入案情事实；后续轮次可补充或更正'}
              disabled={busy || !enabled}
            />
            <div className='np-assistant__composer-footer'>
              <span>{mode === 'provider'
                ? `本次对话的历轮原话会发往 ${providerOrigin(targetUrl) || '待配置的提供方 origin'}；结果仅供核对，不会自动改写摘要。`
                : '当前使用旧版内置整理，不调用外部模型；结果仅供核对。'}</span>
              <Button
                type='primary'
                aria-label={mode === 'legacy'
                  ? candidate ? '生成摘要候选' : '开始摘要整理'
                  : retryTurnRef.current ? '重试本轮' : conversation.length ? `发送第 ${conversation.length + 1} 轮补充或更正` : '发送原话并生成候选'}
                disabled={!input.trim() || busy || !enabled || containsApiKeyLikeText(input, llm.api_key) ||
                  (mode === 'provider' && !providerReady)}
                loading={busy}
                onClick={sendTurn}
              >
                {mode === 'legacy'
                  ? candidate ? '生成摘要候选' : '开始摘要整理'
                  : retryTurnRef.current ? '重试本轮' : conversation.length ? `发送第 ${conversation.length + 1} 轮补充 / 更正` : '发送原话并生成候选'}
              </Button>
            </div>
          </div>
          {candidate && baseline && (
            <div className='np-assistant__apply'>
              {conversation.length > 0 && (
                <div className='np-assistant__current-turn'>
                  <span>本轮律师原话</span>
                  <p>{conversation[conversation.length - 1].input}</p>
                  <span>{mode === 'provider' ? '模型回应 / 追问' : '旧版模式回应'}</span>
                  <p>{conversation[conversation.length - 1].followUp || '本轮没有追问内容。'}</p>
                </div>
              )}
              <strong>当前待应用摘要候选</strong>
              <pre>{candidate.description}</pre>
              <strong>当前候选律师原话来源（{candidate.sources.filter((source) => source.kind === 'user_input').length} 条）</strong>
              <SourceList items={candidate.sources} />
              {pageChanged && (
                <Alert
                  style={{ margin: '8px 0' }}
                  type='warning'
                  showIcon
                  message='生成候选后页面摘要又被人工修改（含清空）。应用会覆盖人工文字，请先对比下方差异再确认。'
                />
              )}
              <Checkbox checked={reviewed} onChange={(event) => setReviewed(event.target.checked)}>
                已核对来源
              </Checkbox>
              <Button
                type='primary'
                aria-label='应用摘要'
                disabled={!reviewed || busy}
                loading={busy}
                onClick={() => requestApply(false)}
              >
                应用摘要
              </Button>
              {appliedHint && <p style={{ margin: '8px 0', color: '#1677ff' }}>{appliedHint}</p>}
            </div>
          )}
          {stalePair && (
            <div role='alertdialog' aria-label='覆盖确认' className='np-assistant__conflict'>
              <strong>页面当前摘要与生成时不一致，请对比后明确确认</strong>
              <div className='np-assistant__comparison'>
                <div style={{ flex: 1 }}>
                  <p>页面当前（将被覆盖）</p>
                  <pre>{stalePair.pageText || '（已清空）'}</pre>
                </div>
                <div style={{ flex: 1 }}>
                  <p>候选摘要（应用后）</p>
                  <pre>{stalePair.candidate.description}</pre>
                </div>
              </div>
              <Button danger onClick={() => requestApply(true)} disabled={busy}>
                确认覆盖人工修改并应用
              </Button>
              <Button style={{ marginLeft: 8 }} onClick={() => setStalePair(null)} disabled={busy}>
                取消
              </Button>
            </div>
          )}
        </>
      ) : (
        intakeId && revision && <p className='np-assistant__empty'>读取草稿版本后可开始摘要对话。</p>
      )}
    </section>
  )
}

export default NarrowPilotAssistant
