// Runner configuration helpers for the helper's fixed local config file.
//
// Wire contract: GET /api/v1/config returns { config, revision, exists } with
// every secret already replaced by "[redacted]"; PUT /api/v1/config sends
// { config, revision } and is compare-and-swap. The helper restores a
// placeholder that is sent back unchanged, so "leave it empty to keep" must
// actively write the placeholder, not omit the key.
//
// This module owns field projection only. Transport stays in src/api/client.ts.

export const SECRET_PLACEHOLDER = '[redacted]'
export const MAX_CONFIG_BYTES = 1 << 20

export const API_PROTOCOLS = ['openai', 'responses', 'anthropic'] as const
export const DRAWING_MODES = ['luadraw', 'mixed', 'latex', 'asymptote'] as const

/** Top-level model access fields the runner reads (docs/configuration.md). */
export interface ModelForm {
  baseUrl: string
  model: string
  /** Kept as a plain string so an unknown future value survives a form save. */
  api: string
  apiKeyEnv: string
  apiTimeout: string
  stream: '' | 'true' | 'false'
  /** Same preservation rule as api. */
  drawingMode: string
}

export function emptyModelForm(): ModelForm {
  return {
    baseUrl: '',
    model: '',
    api: '',
    apiKeyEnv: '',
    apiTimeout: '',
    stream: '',
    drawingMode: '',
  }
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/** Wire configs are JSON values, so a JSON round-trip is a safe deep clone. */
export function cloneConfig(config: Record<string, unknown>): Record<string, unknown> {
  return JSON.parse(JSON.stringify(config)) as Record<string, unknown>
}

function stringValue(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

export function extractModelForm(config: Record<string, unknown>): ModelForm {
  const drawing = isPlainObject(config.drawing) ? config.drawing : {}
  const api = stringValue(config.api)
  const drawingMode = stringValue(drawing.mode)
  return {
    baseUrl: stringValue(config.base_url),
    model: stringValue(config.model),
    api,
    apiKeyEnv: stringValue(config.api_key_env),
    apiTimeout: typeof config.api_timeout === 'number' ? String(config.api_timeout) : '',
    stream: config.stream === true ? 'true' : config.stream === false ? 'false' : '',
    drawingMode,
  }
}

export type KeyState = 'stored' | 'empty' | 'absent'

/** GET never exposes the real key; only the placeholder or an explicit "". */
export function keyState(config: Record<string, unknown>): KeyState {
  if (!('api_key' in config)) return 'absent'
  return config.api_key === SECRET_PLACEHOLDER ? 'stored' : 'empty'
}

export function hasModelRegistry(config: Record<string, unknown>): boolean {
  return isPlainObject(config.models) && Object.keys(config.models).length > 0
}

export function validateModelForm(form: ModelForm): string {
  const base = form.baseUrl.trim()
  if (base !== '' && base !== SECRET_PLACEHOLDER) {
    let url: URL
    try {
      url = new URL(base)
    } catch {
      return 'base_url 不是有效 URL'
    }
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      return 'base_url 只支持 http 或 https'
    }
    if (url.username || url.password) {
      return 'base_url 不能包含用户名或密码；请改用 api_key/api_key_env'
    }
  }
  const timeout = form.apiTimeout.trim()
  if (timeout !== '') {
    const value = Number(timeout)
    if (!Number.isFinite(value) || value <= 0) return 'api_timeout 必须是正数（秒）'
  }
  return ''
}

export interface SecretDraft {
  /** New key typed in the password field; empty means "no replacement". */
  apiKeyInput: string
  /** Explicitly clear the stored api_key on save. */
  clearKey: boolean
}

/**
 * Project the form back onto the loaded config without dropping fields the
 * form does not know about (session/view/compile/docs and secret headers).
 */
export function buildConfig(
  config: Record<string, unknown>,
  form: ModelForm,
  secret: SecretDraft,
): Record<string, unknown> {
  const invalid = validateModelForm(form)
  if (invalid) throw new Error(invalid)

  const next = cloneConfig(config)

  const text = (key: string, value: string): void => {
    const trimmed = value.trim()
    if (trimmed === '') delete next[key]
    else next[key] = trimmed
  }
  text('base_url', form.baseUrl)
  text('model', form.model)
  if (form.api === '') delete next.api
  else next.api = form.api
  text('api_key_env', form.apiKeyEnv)

  const timeout = form.apiTimeout.trim()
  if (timeout === '') delete next.api_timeout
  else next.api_timeout = Number(timeout)

  if (form.stream === '') delete next.stream
  else next.stream = form.stream === 'true'

  const drawing = isPlainObject(next.drawing) ? { ...next.drawing } : {}
  if (form.drawingMode === '') delete drawing.mode
  else drawing.mode = form.drawingMode
  if (Object.keys(drawing).length === 0) delete next.drawing
  else next.drawing = drawing

  if (secret.clearKey) {
    delete next.api_key
  } else if (secret.apiKeyInput.trim() !== '') {
    next.api_key = secret.apiKeyInput.trim()
  } else if (keyState(config) === 'stored') {
    // Leaving it blank keeps the stored secret: the helper restores placeholders.
    next.api_key = SECRET_PLACEHOLDER
  }

  return next
}

export type ConfigJSONResult =
  | { ok: true; value: Record<string, unknown> }
  | { ok: false; error: string }

export function parseConfigJSON(text: string): ConfigJSONResult {
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch (error) {
    return {
      ok: false,
      error: `JSON 语法错误：${error instanceof Error ? error.message : String(error)}`,
    }
  }
  if (!isPlainObject(parsed)) {
    return { ok: false, error: '配置必须是一个 JSON 对象（不能是数组、字符串或 null）' }
  }
  return { ok: true, value: parsed }
}

export function prettyConfig(config: Record<string, unknown>): string {
  return JSON.stringify(config, null, 2)
}

export function configByteLength(config: Record<string, unknown>): number {
  return new TextEncoder().encode(JSON.stringify(config)).length
}
