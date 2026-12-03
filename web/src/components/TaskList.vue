<script setup lang="ts">
import { computed, ref } from 'vue'
import StatusBadge from './StatusBadge.vue'
import { formatTime } from '../lib/labels'
import type { TaskStatus, TaskSummary } from '../lib/types'

const props = defineProps<{
  tasks: TaskSummary[]
  selectedId: string | null
  loading: boolean
}>()

const emit = defineEmits<{
  (event: 'select', id: string): void
  (event: 'refresh'): void
}>()

const FILTERS: Array<{ key: TaskStatus | 'all'; label: string }> = [
  { key: 'all', label: '全部' },
  { key: 'queued', label: '排队中' },
  { key: 'running', label: '运行中' },
  { key: 'accepted', label: '已接受' },
  { key: 'failed', label: '失败' },
]

const filter = ref<TaskStatus | 'all'>('all')

const visible = computed(() => {
  if (filter.value === 'all') return props.tasks
  return props.tasks.filter((task) => task.status === filter.value)
})

const counts = computed(() => {
  const map = new Map<string, number>()
  for (const task of props.tasks) map.set(task.status, (map.get(task.status) ?? 0) + 1)
  return map
})

function countFor(key: TaskStatus | 'all'): number {
  return key === 'all' ? props.tasks.length : (counts.value.get(key) ?? 0)
}
</script>

<template>
  <aside class="tasklist" aria-label="任务列表">
    <header class="tasklist__head">
      <h2>任务</h2>
      <button type="button" class="tasklist__refresh" :disabled="loading" @click="emit('refresh')">
        {{ loading ? '读取中…' : '刷新' }}
      </button>
    </header>

    <div class="tasklist__filters" role="tablist" aria-label="按状态筛选">
      <button
        v-for="item in FILTERS"
        :key="item.key"
        type="button"
        role="tab"
        class="tasklist__filter"
        :class="{ 'tasklist__filter--on': filter === item.key }"
        :aria-selected="filter === item.key"
        @click="filter = item.key"
      >
        {{ item.label }}
        <span class="tasklist__count">{{ countFor(item.key) }}</span>
      </button>
    </div>

    <p v-if="visible.length === 0" class="tasklist__empty">
      {{ tasks.length === 0 ? '暂无任务。可在右侧登记一个，或切到演示数据查看布局。' : '当前筛选下没有任务。' }}
    </p>

    <ul class="tasklist__items">
      <li v-for="task in visible" :key="task.id">
        <button
          type="button"
          class="tasklist__item"
          :class="{ 'tasklist__item--on': task.id === selectedId }"
          :aria-current="task.id === selectedId ? 'true' : undefined"
          @click="emit('select', task.id)"
        >
          <span class="tasklist__title">{{ task.title }}</span>
          <span class="tasklist__meta">
            <StatusBadge :status="task.status" :raw="task.rawStatus" compact />
            <span v-if="task.execution === 'unconfigured'" class="tasklist__exec">execution 未配置</span>
          </span>
          <span class="tasklist__sub">
            <span>{{ formatTime(task.updatedAt) }}</span>
            <span class="tasklist__id">{{ task.id }}</span>
          </span>
        </button>
      </li>
    </ul>
  </aside>
</template>

<style scoped>
.tasklist {
  min-height: 0;
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--panel, #fff);
}
.tasklist__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.7rem 0.9rem;
  border-bottom: 1px solid var(--line, #e2e5ea);
}
.tasklist__head h2 {
  margin: 0;
  font-size: 0.95rem;
}
.tasklist__refresh {
  font: inherit;
  font-size: 0.78rem;
  padding: 0.2rem 0.6rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #f7f8fa;
  cursor: pointer;
}
.tasklist__refresh:disabled {
  opacity: 0.6;
  cursor: progress;
}
.tasklist__filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.3rem;
  padding: 0.55rem 0.9rem;
  border-bottom: 1px solid var(--line, #e2e5ea);
}
.tasklist__filter {
  font: inherit;
  font-size: 0.75rem;
  padding: 0.15rem 0.5rem;
  border-radius: 999px;
  border: 1px solid transparent;
  background: #f2f4f7;
  color: #3b414a;
  cursor: pointer;
}
.tasklist__filter--on {
  border-color: #1c5bb8;
  background: #e7f0ff;
  color: #1c5bb8;
}
.tasklist__count {
  margin-left: 0.2rem;
  opacity: 0.7;
}
.tasklist__empty {
  margin: 1rem 0.9rem;
  font-size: 0.82rem;
  color: var(--muted, #5b636e);
  line-height: 1.5;
}
.tasklist__items {
  list-style: none;
  margin: 0;
  padding: 0.35rem;
  overflow-y: auto;
  flex: 1 1 auto;
  min-height: 0;
}
.tasklist__item {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  width: 100%;
  text-align: left;
  font: inherit;
  padding: 0.55rem 0.6rem;
  margin-bottom: 0.3rem;
  border-radius: 0.5rem;
  border: 1px solid transparent;
  background: transparent;
  cursor: pointer;
}
.tasklist__item:hover {
  background: #f7f8fa;
}
.tasklist__item--on {
  border-color: #1c5bb8;
  background: #eef4ff;
}
.tasklist__title {
  font-size: 0.86rem;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tasklist__meta {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
}
.tasklist__exec {
  font-size: 0.7rem;
  color: #8a5a00;
}
.tasklist__sub {
  display: flex;
  flex-wrap: wrap;
  gap: 0.2rem 0.6rem;
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
}
.tasklist__id {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
</style>
