<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { EVENT_TYPE_LABELS, formatTime } from '../lib/labels'
import type { HelperEvent } from '../api/types'

const props = defineProps<{
  events: HelperEvent[]
  loading: boolean
  sessionId: string | null
  streamState: string
  streamDetail: string
}>()

const emit = defineEmits<{
  (event: 'load-more'): void
}>()

/** Tool/argument bodies stay collapsed by default; transcripts can be long. */
const expanded = ref(new Set<number>())
const follow = ref(true)
const listEl = ref<HTMLElement | null>(null)

const visible = computed(() => props.events)
const lastSeq = computed(() =>
  props.events.length > 0 ? props.events[props.events.length - 1]!.seq : 0,
)

function toggle(seq: number): void {
  const next = new Set(expanded.value)
  if (next.has(seq)) next.delete(seq)
  else next.add(seq)
  expanded.value = next
}

function onScroll(): void {
  const el = listEl.value
  if (!el) return
  follow.value = el.scrollHeight - el.scrollTop - el.clientHeight < 48
}

watch(
  lastSeq,
  async () => {
    if (!follow.value) return
    await nextTick()
    const el = listEl.value
    if (el) el.scrollTop = el.scrollHeight
  },
  { flush: 'post' },
)

/** Payloads are open-ended; render known fields and fall back to JSON. */
function payloadRecord(value: unknown): Record<string, unknown> | null {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null
}

function stringField(record: Record<string, unknown> | null, key: string): string {
  const value = record?.[key]
  return typeof value === 'string' ? value : ''
}

function bodyFor(event: HelperEvent): string {
  const record = payloadRecord(event.payload)
  if (!record) return typeof event.payload === 'string' ? event.payload : ''
  for (const key of ['text', 'result', 'arguments', 'message'] as const) {
    const value = stringField(record, key)
    if (value) return value
  }
  const status = stringField(record, 'status')
  if (status) return `status → ${status}`
  try {
    return JSON.stringify(record, null, 2)
  } catch {
    return ''
  }
}

function toolOf(event: HelperEvent): string {
  return stringField(payloadRecord(event.payload), 'tool')
}

function typeLabel(event: HelperEvent): string {
  return EVENT_TYPE_LABELS[event.type] ?? event.type
}
</script>

<template>
  <section class="events" aria-label="会话事件">
    <header class="events__head">
      <h3>会话事件</h3>
      <span v-if="streamState !== 'closed'" class="events__stream" :data-state="streamState">
        实时流：{{ streamState }}<template v-if="streamDetail"> · {{ streamDetail }}</template>
      </span>
      <span class="events__meta">
        <span v-if="sessionId">{{ sessionId }}</span>
        <span>seq {{ lastSeq }}</span>
        <button type="button" class="events__more" :disabled="loading || !sessionId" @click="emit('load-more')">
          {{ loading ? '读取中…' : '加载新事件' }}
        </button>
      </span>
    </header>

    <p v-if="!sessionId" class="events__empty">选择任务后显示其会话事件。</p>
    <p v-else-if="events.length === 0" class="events__empty">
      暂无事件。事件在磁盘转录成功后才会投递；断线后可用 <code>after</code> 补发。
    </p>

    <ol v-else ref="listEl" class="events__list" @scroll.passive="onScroll">
      <li v-for="event in visible" :key="event.seq" class="event" :class="`event--${event.type.replace('.', '-')}`">
        <div class="event__head">
          <span class="event__type">{{ typeLabel(event) }}</span>
          <span class="event__seq">#{{ event.seq }}</span>
          <time v-if="event.time" class="event__time">{{ formatTime(event.time) }}</time>
          <button
            v-if="bodyFor(event)"
            type="button"
            class="event__toggle"
            :aria-expanded="expanded.has(event.seq)"
            @click="toggle(event.seq)"
          >
            {{ expanded.has(event.seq) ? '收起' : '展开' }}
          </button>
        </div>
        <p v-if="toolOf(event)" class="event__tool">工具：{{ toolOf(event) }}</p>
        <pre v-if="bodyFor(event) && expanded.has(event.seq)" class="event__body">{{ bodyFor(event) }}</pre>
        <p v-else-if="bodyFor(event)" class="event__preview">{{ bodyFor(event).slice(0, 96) }}</p>
      </li>
    </ol>
  </section>
</template>

<style scoped>
.events {
  display: flex;
  flex-direction: column;
  min-height: 0;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  background: var(--panel, #fff);
}
.events__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
  padding: 0.6rem 0.8rem;
  border-bottom: 1px solid var(--line, #e2e5ea);
}
.events__head h3 {
  margin: 0;
  font-size: 0.9rem;
}
.events__stream {
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 999px;
  padding: 0.05rem 0.5rem;
}
.events__stream[data-state='open'] {
  color: #1c6b39;
  border-color: #b3dfc4;
}
.events__stream[data-state='error'] {
  color: #a11d1d;
  border-color: #f0bcbc;
}
.events__meta {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.74rem;
  color: var(--muted, #5b636e);
  flex-wrap: wrap;
}
.events__more {
  font: inherit;
  font-size: 0.74rem;
  padding: 0.15rem 0.5rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #f7f8fa;
  cursor: pointer;
}
.events__more:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.events__empty {
  margin: 0.9rem;
  font-size: 0.8rem;
  color: var(--muted, #5b636e);
  line-height: 1.5;
}
.events__list {
  list-style: none;
  margin: 0;
  padding: 0.5rem 0.6rem;
  overflow-y: auto;
  flex: 1 1 auto;
  min-height: 8rem;
  max-height: 100%;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}
.event {
  border: 1px solid var(--line, #e2e5ea);
  border-left: 3px solid #b6cdf3;
  border-radius: 0.45rem;
  padding: 0.4rem 0.55rem;
  background: #fcfcfd;
}
.event--tool-failed,
.event--error {
  border-left-color: #f0bcbc;
  background: #fdf6f6;
}
.event--compare-completed,
.event--artifact-created {
  border-left-color: #b3dfc4;
}
.event--message-assistant {
  border-left-color: #cdc0f2;
}
.event__head {
  display: flex;
  align-items: baseline;
  gap: 0.45rem;
  flex-wrap: wrap;
  font-size: 0.75rem;
}
.event__type {
  font-weight: 600;
  color: #2b3038;
}
.event__seq,
.event__time {
  color: var(--muted, #5b636e);
}
.event__toggle {
  margin-left: auto;
  font: inherit;
  font-size: 0.72rem;
  border: 0;
  background: none;
  color: #1c5bb8;
  cursor: pointer;
  text-decoration: underline;
}
.event__tool {
  margin: 0.25rem 0 0;
  font-size: 0.76rem;
  color: #2b3038;
}
.event__preview {
  margin: 0.25rem 0 0;
  font-size: 0.76rem;
  color: var(--muted, #5b636e);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.event__body {
  margin: 0.35rem 0 0;
  padding: 0.45rem 0.55rem;
  font-size: 0.74rem;
  line-height: 1.5;
  background: #f6f7f9;
  border-radius: 0.35rem;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 18rem;
  overflow: auto;
}
</style>
