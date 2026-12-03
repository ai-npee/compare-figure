// Console view models.
//
// Wire shapes (what the helper actually sends) live in src/api/types.ts and are
// the single source of truth for the HTTP contract. This file only adds the
// presentation-side unions the UI needs, plus the mapping from a helper run to
// a console row.

import type { Artifact, HelperEvent, RunError, RunResult, RunSummary } from '../api/types'

export type { Artifact, HelperEvent, RunSummary }

/** Lifecycle states the console can render. The wire field is a plain string. */
export type TaskStatus =
  | 'queued'
  | 'running'
  | 'waiting_input'
  | 'accepted'
  | 'failed'
  | 'cancelled'
  | 'resumable'

export const TASK_STATUSES: readonly TaskStatus[] = [
  'queued',
  'running',
  'waiting_input',
  'accepted',
  'failed',
  'cancelled',
  'resumable',
]

/** Unknown states from a newer helper are shown as-is rather than dropped. */
export function normalizeStatus(value: string): TaskStatus | 'unknown' {
  return (TASK_STATUSES as readonly string[]).includes(value) ? (value as TaskStatus) : 'unknown'
}

/**
 * `execution` is "unconfigured" when a run is register-only (no asset, or a
 * helper without a runner adapter). "runner" means the helper executes it.
 */
export const EXECUTION_UNCONFIGURED = 'unconfigured'

export function isUnconfigured(execution: string): boolean {
  return execution === EXECUTION_UNCONFIGURED
}

/** A run as the sidebar needs it. */
export interface TaskSummary {
  id: string
  sessionId: string
  title: string
  status: TaskStatus | 'unknown'
  /** Raw status string, shown when it is not a known state. */
  rawStatus: string
  execution: string
  createdAt: string
  updatedAt: string
}

export function toTaskSummary(run: RunSummary): TaskSummary {
  return {
    id: run.id,
    sessionId: run.session_id,
    title: run.label && run.label.trim() !== '' ? run.label : `未命名任务 ${run.id.slice(0, 8)}`,
    status: normalizeStatus(run.status),
    rawStatus: run.status,
    execution: run.execution,
    createdAt: run.created_at,
    updatedAt: run.updated_at,
  }
}

/** A run plus the artifacts the helper reports for it. */
export interface TaskDetail extends TaskSummary {
  drawingMode?: string
  assetId?: string
  contextBytes?: number
  cancelRequested: boolean
  result?: RunResult
  error?: RunError
  artifacts: Artifact[]
}

export function toTaskDetail(run: RunSummary, artifacts: Artifact[] = []): TaskDetail {
  return {
    ...toTaskSummary(run),
    drawingMode: run.drawing_mode,
    assetId: run.asset_id,
    contextBytes: run.context_bytes,
    cancelRequested: run.cancel_requested === true,
    result: run.result,
    error: run.error,
    artifacts,
  }
}

/** Console data source: the built-in demo fixtures or the local helper. */
export type DataSourceMode = 'demo' | 'local'
