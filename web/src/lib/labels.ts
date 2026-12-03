import type { TaskStatus } from './types'

/** Human labels; kept in one place so screens cannot drift apart. */
export const STATUS_LABELS: Record<TaskStatus, string> = {
  queued: '排队中',
  running: '运行中',
  waiting_input: '等待输入',
  accepted: '已接受',
  failed: '失败',
  cancelled: '已取消',
  resumable: '可恢复',
}

/**
 * Helper event types this build recognizes. Unknown types are rendered with
 * their raw string so a newer helper does not silently lose information.
 */
export const EVENT_TYPE_LABELS: Record<string, string> = {
  'session.started': '会话开始',
  'message.assistant': '模型消息',
  'tool.requested': '工具请求',
  'tool.completed': '工具完成',
  'tool.failed': '工具失败',
  'compare.completed': '比对完成',
  'status.changed': '状态变更',
  'artifact.created': '产物生成',
  'console.draft': '本地草稿',
  error: '错误',
}

/** Stages the helper actually reports on the happy path, in order. */
export const FLOW_STAGES: readonly TaskStatus[] = ['queued', 'running', 'accepted']

export function formatTime(iso: string): string {
  const parsed = Date.parse(iso)
  if (Number.isNaN(parsed)) return iso
  const date = new Date(parsed)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '—'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}
