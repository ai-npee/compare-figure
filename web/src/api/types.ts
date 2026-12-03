// Wire types for the local Go helper (package web, Version compare-figure-web/1).
// These mirror go/web/store.go and go/web/config.go exactly; keep them in sync.

export interface ApiEnvelope<T> {
  version: string
  ok: true
  data: T
}

export interface ApiFailure {
  version: string
  ok: false
  error: { code: string; message: string }
}

/** GET /api/v1/health */
export interface HealthData {
  status: string
  mode: string
  /**
   * True when the helper has wired a real runner. A create request still only
   * executes when it carries an uploaded asset_id; legacy `{label}` runs remain
   * register-only even on a runner-enabled helper.
   */
  runner_execution: boolean
  runner?: string
  event_stream?: string
  production_transcript_view?: boolean
  /** Independent one-image upload cap; absent on older helpers. */
  asset_upload_bytes?: number
}

export type RunStatus =
  | 'queued'
  | 'running'
  | 'waiting_input'
  | 'accepted'
  | 'failed'
  | 'cancelled'
  | 'resumable'

export type DrawingMode = 'luadraw' | 'mixed' | 'latex' | 'asymptote'

/** GET /api/v1/assets/{id} is bytes, not JSON; metadata comes from the upload. */
export interface Asset {
  id: string
  mime: string
  width: number
  height: number
  bytes: number
  sha256: string
  created_at: string
}

export interface AssetUpload {
  asset: Asset
}

/** Sanitized runner summary; all numeric/boolean fields are optional. */
export interface RunResult {
  ok: boolean
  submitted: boolean
  best_overlap?: number
  scale_dev?: number
  uncertain?: boolean
  accepted_as_is?: boolean
  submit_attempts?: number
  warnings?: string[]
  source_language?: string
  engine?: string
  backend?: string
  /** The figure embeds a local crop of the reference, so it is not pure vector. */
  contains_raster: boolean
  /**
   * Validated embedded crops. Paths are never sent: only the basename, the
   * reported metrics and the opaque artifact id.
   */
  embedded_images?: EmbeddedImage[]
}

/** go/web/store.go EmbeddedImage: basename + opaque id, never a path. */
export interface EmbeddedImage {
  name: string
  format?: string
  bytes?: number
  width_px?: number
  height_px?: number
  sha256?: string
  artifact_id: string
}

export interface RunError {
  code: string
  message: string
  detail?: string
}

/** go/web/store.go Run. `label` is omitted by the server when empty. */
export interface RunSummary {
  id: string
  session_id: string
  label?: string
  status: string
  /** "unconfigured" for register-only runs; "runner" when the backend executes. */
  execution: string
  drawing_mode?: DrawingMode | string
  asset_id?: string
  context_bytes?: number
  cancel_requested?: boolean
  result?: RunResult
  error?: RunError
  created_at: string
  updated_at: string
}

/** POST /api/v1/runs: omit asset_id only for the legacy register-only path. */
export interface CreateRunInput {
  label?: string
  asset_id?: string
  context?: string
  drawing_mode?: DrawingMode
}

/** Artifact paths are never exposed over HTTP; only opaque ids and names. */
export interface Artifact {
  id: string
  name: string
}

/** GET /api/v1/runs/{id} */
export interface RunDetail {
  run: RunSummary
  artifacts: Artifact[]
}

/** One helper event as stored in events.jsonl and pushed over SSE. */
export interface HelperEvent {
  version: string
  session_id: string
  seq: number
  type: string
  payload: unknown
  /** Optional RFC3339 timestamp; older transcripts omit it. */
  time?: string
}

/** GET /api/v1/sessions/{id}/events */
export interface EventsPage {
  events: HelperEvent[]
  next_after: number
}

/** GET/PUT /api/v1/config */
export interface ConfigView {
  config: Record<string, unknown>
  /** sha256 of the file bytes; empty only when the file is missing. */
  revision: string
  exists: boolean
}

/** GET /api/v1/config/schema */
export interface ConfigSchema {
  type: string
  required: string[]
  properties: Record<string, unknown>
  additionalProperties: boolean
  config_path_selectable: boolean
  secret_placeholder: string
}

/** Environment probes are sanitized server-side and intentionally open-ended. */
export type EnvironmentData = Record<string, unknown>
