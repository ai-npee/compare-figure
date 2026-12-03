// Synthetic demo fixtures for the layout, used when no local helper is running.
//
// Fabricated values only: no session transcript, artifact or metric from runs/
// is included. Demo runs always carry execution="unconfigured" so the UI never
// implies real drawing work happened.

import type { Artifact, HelperEvent, TaskDetail, TaskStatus } from './types'
import { EXECUTION_UNCONFIGURED } from './types'

const DEMO_NOW = Date.parse('2026-12-03T09:00:00+08:00')

function iso(minutes: number): string {
  return new Date(DEMO_NOW + minutes * 60_000).toISOString()
}

const DEMO_ARTIFACTS: Artifact[] = [
  { id: 'demo-tex', name: 'submitted.tex' },
  { id: 'demo-pdf', name: 'submitted.pdf' },
  { id: 'demo-png', name: 'preview.png' },
]

function detail(input: {
  id: string
  label: string
  status: TaskStatus
  created: number
  updated: number
  artifacts?: Artifact[]
}): TaskDetail {
  return {
    id: input.id,
    sessionId: `session-${input.id}`,
    title: input.label,
    status: input.status,
    rawStatus: input.status,
    execution: EXECUTION_UNCONFIGURED,
    cancelRequested: false,
    createdAt: iso(input.created),
    updatedAt: iso(input.updated),
    artifacts: input.artifacts ?? [],
  }
}

let runs: TaskDetail[] = [
  detail({ id: 'demo-0001', label: '示例：双环图（演示）', status: 'queued', created: 0, updated: 1, artifacts: DEMO_ARTIFACTS }),
  detail({ id: 'demo-0002', label: '示例：球锥剖面（演示）', status: 'running', created: 5, updated: 12 }),
  detail({ id: 'demo-0003', label: '示例：相贯线（演示）', status: 'failed', created: 2, updated: 9 }),
]

let clock = 30

export class DemoSource {
  list(): TaskDetail[] {
    return [...runs]
  }

  get(id: string): TaskDetail {
    const found = runs.find((run) => run.id === id)
    if (!found) throw new Error(`演示任务不存在：${id}`)
    return found
  }

  /** Demo-only analogue of POST /runs, which accepts just a label. */
  create(label: string): TaskDetail {
    clock += 1
    const id = `demo-${String(runs.length + 1).padStart(4, '0')}`
    const run = detail({
      id,
      label: label.trim() === '' ? `演示任务 ${id}` : label.trim(),
      status: 'queued',
      created: clock,
      updated: clock,
    })
    runs = [run, ...runs]
    return run
  }

  /** Demo-only helper so the status flow can be exercised. */
  advance(id: string, status: TaskStatus): void {
    clock += 1
    runs = runs.map((run) =>
      run.id === id
        ? { ...run, status, rawStatus: status, updatedAt: iso(clock) }
        : run,
    )
  }

  events(id: string, after: number): { events: HelperEvent[]; next: number } {
    const run = this.get(id)
    const frames: Array<[string, unknown]> = [
      ['session.started', { text: '演示会话已开始（非真实运行）' }],
      ['status.changed', { status: run.status }],
      ['tool.requested', { tool: 'document_search', arguments: '{"action":"search","query":"演示关键词"}' }],
      ['tool.completed', { tool: 'document_search', result: '演示：此处应显示文档检索正文' }],
      ['error', { message: '演示：helper 尚未接线，execution 仍为 unconfigured' }],
    ]
    const all: HelperEvent[] = frames.map(([type, payload], index) => ({
      version: 'compare-figure-web/1',
      session_id: run.sessionId,
      seq: index + 1,
      type,
      payload,
    }))
    const events = all.filter((event) => event.seq > after)
    return { events, next: events.length > 0 ? events[events.length - 1]!.seq : after }
  }
}
