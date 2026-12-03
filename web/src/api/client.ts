import { accessToken, apiBase } from '../settings'
import type {
  ApiEnvelope,
  ApiFailure,
  Artifact,
  Asset,
  AssetUpload,
  ConfigSchema,
  ConfigView,
  CreateRunInput,
  EnvironmentData,
  EventsPage,
  HealthData,
  RunDetail,
  RunSummary
} from './types'

const API_ROOT = '/api/v1'

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

type QueryValue = string | number | undefined | null

function query(params?: Record<string, QueryValue>): string {
  if (!params) return ''
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue
    search.set(key, String(value))
  }
  const text = search.toString()
  return text ? `?${text}` : ''
}

/** Builds a /api/v1 URL, same-origin unless the user configured a base. */
export function apiUrl(path: string, params?: Record<string, QueryValue>): string {
  const base = apiBase()
  const root = base ? `${base}${API_ROOT}` : API_ROOT
  return `${root}${path}${query(params)}`
}

export function authHeaders(extra?: Record<string, string>): Record<string, string> {
  const headers: Record<string, string> = { Accept: 'application/json', ...extra }
  const token = accessToken()
  if (token) headers.Authorization = `Bearer ${token}`
  return headers
}

function describe(status: number, serverMessage: string | undefined, code = ''): string {
  switch (status) {
    case 0:
      return '无法连接本地 helper：请确认 serve 已启动，并检查地址与访问令牌。'
    case 400:
      return `请求被拒绝：${serverMessage ?? '参数无效。'}`
    case 401:
      return '访问令牌无效或已过期。每次 serve 启动都会生成新令牌，请在设置中更新。'
    case 403:
      return 'helper 拒绝了这个页面的来源。请经由 dev/preview 代理或与 helper 同源访问，不要直接用 file://，也不要用别的端口。'
    case 404:
      return serverMessage === 'route not implemented'
        ? 'helper 未实现该接口。'
        : `未找到：${serverMessage ?? '对象不存在。'}`
    case 409:
      return code === 'revision_conflict'
        ? '配置已被其他页面或进程修改，需要重新加载后再保存。'
        : serverMessage ?? '当前状态不允许这个操作，请刷新后重试。'
    case 413:
      return `请求体超过 helper 的大小限制：${serverMessage ?? '请换一张更小的图片。'}`
    case 415:
      return serverMessage ?? '请求的 Content-Type 不被接受。'
    case 422:
      return `预检失败：${serverMessage ?? 'runner 拒绝了这份输入。'}`
    case 429:
      return '实时连接数已达上限（helper 最多允许 8 条），请关闭其他标签页的实时流。'
    case 503:
      return `helper 正在关闭，暂时不能接受任务：${serverMessage ?? ''}`.trim()
    default:
      return serverMessage ?? `helper 返回 HTTP ${status}。`
  }
}

interface RequestOptions {
  method?: string
  body?: unknown
  params?: Record<string, QueryValue>
  signal?: AbortSignal
}

async function unwrap(response: Response): Promise<unknown> {
  const text = await response.text()
  let parsed: unknown
  if (text !== '') {
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = undefined
    }
  }
  const failure = parsed as ApiFailure | undefined
  const success = parsed as ApiEnvelope<unknown> | undefined
  if (!response.ok || !success || success.ok !== true) {
    const info = failure && failure.ok === false ? failure.error : undefined
    const code = info?.code ?? `http_${response.status}`
    throw new ApiError(response.status, code, describe(response.status, info?.message, code))
  }
  return success.data
}

async function call(path: string, options: RequestOptions = {}): Promise<unknown> {
  const headers = authHeaders()
  let body: string | undefined
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(options.body)
  }
  let response: Response
  try {
    response = await fetch(apiUrl(path, options.params), {
      method: options.method ?? 'GET',
      headers,
      body,
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      signal: options.signal
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new ApiError(0, 'network', describe(0, undefined))
  }
  return unwrap(response)
}

/**
 * Uploads exactly one reference image. The helper rejects text fields and more
 * than one file part; the returned opaque asset ID is the only handle the run
 * API accepts.
 */
export async function uploadAsset(file: File, signal?: AbortSignal): Promise<Asset> {
  const form = new FormData()
  form.append('file', file, file.name)
  let response: Response
  try {
    response = await fetch(apiUrl('/assets'), {
      method: 'POST',
      headers: authHeaders(),
      body: form,
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      signal
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new ApiError(0, 'network', describe(0, undefined))
  }
  const data = (await unwrap(response)) as AssetUpload
  return data.asset
}

export async function getHealth(signal?: AbortSignal): Promise<HealthData> {
  return (await call('/health', { signal })) as HealthData
}

export async function getEnvironment(signal?: AbortSignal): Promise<EnvironmentData> {
  return (await call('/environment', { signal })) as EnvironmentData
}

export async function getConfigSchema(signal?: AbortSignal): Promise<ConfigSchema> {
  return (await call('/config/schema', { signal })) as ConfigSchema
}

export async function readConfig(signal?: AbortSignal): Promise<ConfigView> {
  return (await call('/config', { signal })) as ConfigView
}

/**
 * Compare-and-swap write. `revision` must be the value just read; a stale
 * revision yields 409 revision_conflict and nothing is written.
 */
export async function writeConfig(config: Record<string, unknown>, revision: string): Promise<ConfigView> {
  return (await call('/config', { method: 'PUT', body: { config, revision } })) as ConfigView
}

export async function listRuns(signal?: AbortSignal): Promise<RunSummary[]> {
  const data = (await call('/runs', { signal })) as { runs: RunSummary[] | null }
  return data.runs ?? []
}

/**
 * With an asset_id the helper preflights and starts a real drawing run
 * (synchronous precheck, up to ~60 s). Without one it keeps the legacy
 * register-only path, so callers must only send label in that case.
 */
export async function createRun(input: CreateRunInput): Promise<RunSummary> {
  return (await call('/runs', { method: 'POST', body: input })) as RunSummary
}

/** 202: cancellation is recorded; wait for run.completed before showing terminal. */
export async function cancelRun(id: string): Promise<RunSummary> {
  return (await call(`/runs/${encodeURIComponent(id)}/cancel`, { method: 'POST' })) as RunSummary
}

/** 202: same workspace/input; events run.resumed -> run.started -> run.completed. */
export async function resumeRun(id: string): Promise<RunSummary> {
  return (await call(`/runs/${encodeURIComponent(id)}/resume`, { method: 'POST' })) as RunSummary
}

export async function getRun(id: string, signal?: AbortSignal): Promise<RunDetail> {
  return (await call(`/runs/${encodeURIComponent(id)}`, { signal })) as RunDetail
}

export async function listEvents(
  id: string,
  after: number,
  limit = 200,
  signal?: AbortSignal
): Promise<EventsPage> {
  return (await call(`/sessions/${encodeURIComponent(id)}/events`, {
    params: { after, limit },
    signal
  })) as EventsPage
}

/**
 * Artifacts are served as attachments behind the same Bearer check, so they
 * cannot be used as an <img src>. Fetch the bytes and hand back a blob.
 */
export async function fetchArtifact(id: string, artifact: Artifact, signal?: AbortSignal): Promise<Blob> {
  const url = apiUrl(`/sessions/${encodeURIComponent(id)}/artifacts/${encodeURIComponent(artifact.id)}`)
  let response: Response
  try {
    response = await fetch(url, {
      headers: authHeaders({ Accept: '*/*' }),
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      signal
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new ApiError(0, 'network', describe(0, undefined))
  }
  if (!response.ok) {
    // Binary routes answer with the JSON failure envelope too.
    let code = `http_${response.status}`
    let message: string | undefined
    try {
      const body = (await response.json()) as ApiFailure
      if (body && body.ok === false) {
        code = body.error.code
        message = body.error.message
      }
    } catch {
      // Keep the status-derived message.
    }
    throw new ApiError(response.status, code, describe(response.status, message))
  }
  return response.blob()
}

/** Text artifacts are editable sources; refuse absurd sizes instead of hanging. */
export const MAX_TEXT_ARTIFACT_BYTES = 512 * 1024
