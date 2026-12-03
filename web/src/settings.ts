import { reactive } from 'vue'

/**
 * Browser-local connection settings.
 *
 * Only the helper origin and the helper access token live here. Model/API
 * configuration is never stored in the browser: it is owned by the helper's
 * config file and reached through /api/v1/config.
 *
 * The token is a per-startup capability printed by `serve`. It is kept in
 * localStorage so a reload does not lose it, and it is never logged, never put
 * in a URL, and never sent anywhere except the configured helper origin.
 */

const STORAGE_KEY = 'compare-figure.web.settings.v1'

export interface StoredSettings {
  /** Empty means "same origin as this page" (the dev/preview proxy). */
  base: string
  token: string
}

const EMPTY: StoredSettings = { base: '', token: '' }

export type BaseCheck = { ok: true; base: string } | { ok: false; error: string }

/** Accepts an empty value or an absolute http(s) origin without credentials. */
export function checkBase(value: string): BaseCheck {
  const text = value.trim()
  if (text === '') return { ok: true, base: '' }
  let url: URL
  try {
    url = new URL(text)
  } catch {
    return { ok: false, error: '请填写完整地址，例如 http://127.0.0.1:8090' }
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    return { ok: false, error: '只支持 http 或 https' }
  }
  if (url.username || url.password) {
    return { ok: false, error: '不要在地址里写用户名或密码' }
  }
  if (url.search || url.hash) {
    return { ok: false, error: '地址不能带查询参数或锚点' }
  }
  const pathname = url.pathname.replace(/\/+$/, '')
  if (pathname !== '') {
    return { ok: false, error: '只填写协议、主机和端口，不要加路径' }
  }
  return { ok: true, base: url.origin }
}

function load(): StoredSettings {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return { ...EMPTY }
    const parsed = JSON.parse(raw) as Partial<StoredSettings>
    const checked = checkBase(typeof parsed.base === 'string' ? parsed.base : '')
    return {
      base: checked.ok ? checked.base : '',
      token: typeof parsed.token === 'string' ? parsed.token : ''
    }
  } catch {
    // Unreadable or unavailable storage must not break the console.
    return { ...EMPTY }
  }
}

export const settings = reactive<StoredSettings>(load())

let persistError = ''

export function persist(): string {
  persistError = ''
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ base: settings.base, token: settings.token }))
  } catch {
    persistError = '浏览器拒绝写入本地存储，本次设置只对当前页面有效'
  }
  return persistError
}

/** Validates and applies new settings. Returns an error message or ''. */
export function applySettings(next: { base: string; token: string }): string {
  const checked = checkBase(next.base)
  if (!checked.ok) return checked.error
  settings.base = checked.base
  // An empty token field means "keep the stored capability token", matching
  // the placeholder. The explicit clear button removes it instead.
  const token = next.token.trim()
  if (token !== '') settings.token = token
  return persist()
}

export function clearSettings(): void {
  settings.base = ''
  settings.token = ''
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch {
    // Nothing else to do; in-memory settings are already cleared.
  }
}

/** Absolute helper origin, or '' for same-origin requests. */
export function apiBase(): string {
  return settings.base
}

export function accessToken(): string {
  return settings.token
}

export function hasToken(): boolean {
  return settings.token !== ''
}

/** The helper issues 48 lowercase hex characters; used only as a hint. */
export function tokenLooksValid(): boolean {
  return /^[0-9a-f]{48}$/.test(settings.token)
}
