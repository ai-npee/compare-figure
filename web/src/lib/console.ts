// Console state.
//
// One place owns "what the page shows": the task list, the selected task, the
// event buffer and the helper health. Transport is src/api/* (the single wire
// contract); this module never builds URLs itself, so a contract change only
// touches src/api/.

import { computed, ref, shallowRef } from 'vue'
import {
  ApiError,
  cancelRun,
  createRun,
  getEnvironment,
  getHealth,
  getRun,
  listEvents,
  listRuns,
  resumeRun,
  uploadAsset,
} from '../api/client'
import { streamEvents, type StreamStatus } from '../api/sse'
import type {
  Asset,
  CreateRunInput,
  EnvironmentData,
  HealthData,
  HelperEvent,
  RunSummary,
} from '../api/types'
import { DemoSource } from './demo'
import type { DataSourceMode, TaskDetail, TaskSummary } from './types'
import { toTaskDetail, toTaskSummary } from './types'

/** Rendered events cap; older frames stay on the helper's disk transcript. */
const EVENT_LIMIT = 300

function describeError(error: unknown): string {
  if (error instanceof ApiError) return error.message
  if (error instanceof Error) return error.message
  return String(error)
}

export function useConsole(initialMode: DataSourceMode) {
  const demo = new DemoSource()

  const mode = ref<DataSourceMode>(initialMode)
  const tasks = ref<TaskSummary[]>([])
  const selected = shallowRef<TaskDetail | null>(null)
  const events = ref<HelperEvent[]>([])
  const health = shallowRef<HealthData | null>(null)
  const environment = shallowRef<EnvironmentData | null>(null)

  const loading = ref(false)
  const busy = ref(false)
  const error = ref('')
  const notice = ref('')
  const streamState = ref<StreamStatus>('closed')
  const streamDetail = ref('')

  let cursor = 0
  let stopStream: (() => void) | null = null
  let pollTimer: ReturnType<typeof setInterval> | null = null

  const isDemo = computed(() => mode.value === 'demo')

  /** True while the helper has no runner adapter: runs never execute. */
  const executionUnconfigured = computed(() => {
    if (isDemo.value) return true
    if (health.value) return health.value.runner_execution === false
    return true
  })

  async function run<T>(work: () => Promise<T>, label: string): Promise<T | null> {
    loading.value = true
    error.value = ''
    try {
      return await work()
    } catch (caught) {
      if (caught instanceof DOMException && caught.name === 'AbortError') return null
      error.value = `${label}：${describeError(caught)}`
      return null
    } finally {
      loading.value = false
    }
  }

  function stopEvents(): void {
    stopStream?.()
    stopStream = null
    stopPolling()
    streamState.value = 'closed'
    streamDetail.value = ''
  }

  function stopPolling(): void {
    if (pollTimer !== null) {
      clearInterval(pollTimer)
      pollTimer = null
    }
  }

  /** Poll while a runner owns the task; SSE also refreshes, this is the fallback. */
  function ensurePolling(): void {
    const task = selected.value
    if (isDemo.value || !task || (task.status !== 'queued' && task.status !== 'running')) {
      stopPolling()
      return
    }
    if (pollTimer !== null) return
    pollTimer = setInterval(() => void refreshSelected(), 2000)
  }

  function applyRun(run: RunSummary, artifacts = selected.value?.id === run.id ? selected.value.artifacts : []): void {
    const summary = toTaskSummary(run)
    const index = tasks.value.findIndex((item) => item.id === summary.id)
    if (index >= 0) tasks.value[index] = summary
    else tasks.value = [summary, ...tasks.value]
    if (selected.value?.id === run.id) selected.value = toTaskDetail(run, artifacts)
    if (
      summary.status === 'accepted' ||
      summary.status === 'failed' ||
      summary.status === 'cancelled' ||
      summary.status === 'resumable'
    ) {
      notice.value = ''
    }
  }

  /** Quiet refresh used by SSE and the running-task poller. */
  async function refreshSelected(): Promise<void> {
    if (isDemo.value || !selected.value) return
    const id = selected.value.id
    try {
      const found = await getRun(id)
      if (selected.value?.id !== id) return
      applyRun(found.run, found.artifacts ?? [])
      ensurePolling()
    } catch {
      // The next poll or manual refresh retries; do not overwrite the page error.
    }
  }

  async function loadHealth(): Promise<void> {
    if (isDemo.value) {
      health.value = { status: 'demo', mode: 'demo', runner_execution: false }
      environment.value = { host: 'demo（未探测本机）' }
      return
    }
    const [h, env] = await Promise.all([
      run(() => getHealth(), '读取 helper 状态失败'),
      run(() => getEnvironment(), '读取宿主环境失败'),
    ])
    if (h) health.value = h
    if (env) environment.value = env
  }

  async function refreshTasks(): Promise<void> {
    if (isDemo.value) {
      tasks.value = demo.list().map((task) => task as TaskSummary)
    } else {
      const list = await run(() => listRuns(), '读取任务列表失败')
      if (!list) return
      tasks.value = list.map(toTaskSummary)
    }
    if (!selected.value && tasks.value.length > 0) await selectTask(tasks.value[0]!.id)
  }

  async function selectTask(id: string): Promise<void> {
    stopEvents()
    const detail = await run<TaskDetail>(
      async () => {
        if (isDemo.value) return demo.get(id)
        const found = await getRun(id)
        return toTaskDetail(found.run, found.artifacts ?? [])
      },
      '读取任务详情失败',
    )
    if (!detail) return
    selected.value = detail
    events.value = []
    cursor = 0
    await loadEvents(id)
    if (!isDemo.value) {
      subscribe()
      ensurePolling()
    }
  }

  async function loadEvents(id: string): Promise<void> {
    const sessionId = selected.value?.sessionId ?? id
    if (isDemo.value) {
      const page = demo.events(id, cursor)
      events.value = mergeEvents(page.events, events.value)
      cursor = page.next
      return
    }
    const page = await run(() => listEvents(sessionId, cursor), '读取会话事件失败')
    if (!page) return
    events.value = mergeEvents(page.events, events.value)
    cursor = typeof page.next_after === 'number' ? page.next_after : cursor
  }

  function mergeEvents(incoming: HelperEvent[], current: HelperEvent[]): HelperEvent[] {
    const seen = new Set(current.map((event) => event.seq))
    const merged = [...current]
    for (const event of incoming) {
      if (!seen.has(event.seq)) merged.push(event)
    }
    merged.sort((a, b) => a.seq - b.seq)
    return merged.length > EVENT_LIMIT ? merged.slice(merged.length - EVENT_LIMIT) : merged
  }

  /** Live SSE; the helper only emits when a runner adapter exists. */
  function subscribe(): void {
    const sessionId = selected.value?.sessionId
    if (!sessionId) return
    stopStream = streamEvents(sessionId, cursor, {
      onEvent: (event) => {
        if (event.seq <= cursor && events.value.some((item) => item.seq === event.seq)) return
        events.value = mergeEvents([event], events.value)
        if (event.seq > cursor) cursor = event.seq
        if (event.type.startsWith('run.')) void refreshSelected()
      },
      onStatus: (status, detail) => {
        streamState.value = status
        streamDetail.value = detail ?? ''
      },
    })
  }

  async function createTask(input: CreateRunInput): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      const label = input.label?.trim() ?? ''
      let summary: TaskSummary
      let drawingMode: string | undefined
      if (isDemo.value) {
        const demoTask = demo.create(label)
        summary = {
          id: demoTask.id,
          sessionId: demoTask.sessionId,
          title: demoTask.title,
          status: demoTask.status,
          rawStatus: demoTask.rawStatus,
          execution: demoTask.execution,
          createdAt: demoTask.createdAt,
          updatedAt: demoTask.updatedAt,
        }
      } else {
        const run = await createRun({ ...input, label: label || undefined })
        summary = toTaskSummary(run)
        drawingMode = run.drawing_mode
      }
      notice.value =
        summary.execution === 'runner'
          ? `已开始绘图任务 ${summary.id}（status ${summary.rawStatus}，mode ${drawingMode ?? '默认'}）`
          : `已登记任务 ${summary.id}（status ${summary.rawStatus}，execution ${summary.execution}）`
      await refreshTasks()
      await selectTask(summary.id)
      return true
    } catch (caught) {
      error.value = `创建任务失败：${describeError(caught)}`
      return false
    } finally {
      busy.value = false
    }
  }

  /** Upload one reference image; the component owns the preview and file state. */
  async function uploadReference(file: File): Promise<Asset> {
    busy.value = true
    try {
      return await uploadAsset(file)
    } catch (caught) {
      throw new Error(describeError(caught))
    } finally {
      busy.value = false
    }
  }

  async function cancelTask(id: string): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      const updated = await cancelRun(id)
      applyRun(updated)
      if (updated.status === 'queued' || updated.status === 'running') {
        notice.value = '已请求取消；执行器停止后会收到 run.completed 事件。'
      }
      await refreshTasks()
      ensurePolling()
      return true
    } catch (caught) {
      error.value = `取消任务失败：${describeError(caught)}`
      return false
    } finally {
      busy.value = false
    }
  }

  async function resumeTask(id: string): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      const updated = await resumeRun(id)
      applyRun(updated)
      if (updated.status === 'queued' || updated.status === 'running') {
        notice.value = '已恢复任务：同一 workspace 与输入，等待 run.started。'
      }
      await refreshTasks()
      ensurePolling()
      return true
    } catch (caught) {
      error.value = `恢复任务失败：${describeError(caught)}`
      return false
    } finally {
      busy.value = false
    }
  }

  /** Demo-only status change so the status flow can be inspected. */
  function demoAdvance(status: TaskDetail['status']): void {
    const task = selected.value
    if (!task || !isDemo.value) return
    if (status === 'unknown') return
    demo.advance(task.id, status)
    void refreshTasks().then(() => selectTask(task.id))
  }


  function setMode(next: DataSourceMode): void {
    if (next === mode.value) return
    stopEvents()
    mode.value = next
    stopPolling()
    tasks.value = []
    selected.value = null
    events.value = []
    cursor = 0
    error.value = ''
    notice.value = ''
  }

  async function init(): Promise<void> {
    await loadHealth()
    await refreshTasks()
  }

  return {
    mode,
    isDemo,
    executionUnconfigured,
    tasks,
    selected,
    events,
    health,
    environment,
    loading,
    busy,
    error,
    notice,
    streamState,
    streamDetail,
    setMode,
    init,
    refreshTasks,
    selectTask,
    loadEvents,
    createTask,
    uploadReference,
    cancelTask,
    resumeTask,
    refreshSelected,
    demoAdvance,
    stopEvents,
    describeError,
  }
}

export type Console = ReturnType<typeof useConsole>
