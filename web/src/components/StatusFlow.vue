<script setup lang="ts">
import { computed } from 'vue'
import { FLOW_STAGES, STATUS_LABELS } from '../lib/labels'
import type { TaskStatus } from '../lib/types'

const props = defineProps<{
  status: TaskStatus | 'unknown'
}>()

const TERMINAL: TaskStatus[] = ['failed', 'cancelled', 'resumable']

const known = computed(() => props.status !== 'unknown')
const isAccepted = computed(() => props.status === 'accepted')
const isTerminal = computed(() => known.value && TERMINAL.includes(props.status as TaskStatus))
const currentIndex = computed(() =>
  known.value ? FLOW_STAGES.indexOf(props.status as TaskStatus) : -1,
)
/** failed/cancelled/resumable all happen after the run has started. */
const abortedIndex = computed(() => (isTerminal.value ? 1 : -1))

const note = computed(() => {
  switch (props.status) {
    case 'accepted':
      return '已完成：任务已接受；产物可在“产物”区下载。'
    case 'failed':
      return '失败：查看执行结果与会话事件中的错误；工具错误、pass:false 与任务失败是三件不同的事。'
    case 'cancelled':
      return '已取消：HTTP 断开不会自动取消任务；恢复需显式点击恢复。'
    case 'resumable':
      return '可恢复：将复用原输入指纹、参考图哈希与绘图模式，不混用其他输入。'
    case 'waiting_input':
      return '该状态不是 helper 生命周期阶段；消息草稿不会写入真实事件流。'
    default:
      return known.value ? '' : 'helper 返回了未识别的状态；保留原始字符串，不猜测阶段。'
  }
})

function stageClass(index: number): Record<string, boolean> {
  if (isAccepted.value) return { 'flow__step--done': true }
  if (isTerminal.value) {
    return {
      'flow__step--unreached-done': index < abortedIndex.value,
      'flow__step--aborted': index === abortedIndex.value,
      'flow__step--future': index > abortedIndex.value,
    }
  }
  return {
    'flow__step--done': index < currentIndex.value,
    'flow__step--active': index === currentIndex.value,
    'flow__step--future': index > currentIndex.value,
  }
}
</script>

<template>
  <section class="flow" :class="{ 'flow--terminal': isTerminal }">
    <header class="flow__head">
      <h3>状态流</h3>
      <span class="flow__current">
        {{ status === 'unknown' ? '未知状态' : STATUS_LABELS[status] }}
      </span>
    </header>
    <ol class="flow__steps">
      <li
        v-for="(stage, index) in FLOW_STAGES"
        :key="stage"
        class="flow__step"
        :class="stageClass(index)"
        :aria-current="!isTerminal && !isAccepted && index === currentIndex ? 'step' : undefined"
      >
        <span class="flow__marker" aria-hidden="true">{{ index + 1 }}</span>
        <span class="flow__label">{{ STATUS_LABELS[stage] }}</span>
      </li>
    </ol>
    <p v-if="note" class="flow__note">{{ note }}</p>
  </section>
</template>

<style scoped>
.flow {
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  padding: 0.75rem 0.9rem;
  background: var(--panel, #fff);
}
.flow__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.6rem;
}
.flow__head h3 {
  margin: 0;
  font-size: 0.9rem;
  font-weight: 600;
}
.flow__current {
  font-size: 0.78rem;
  color: var(--muted, #5b636e);
}
.flow__steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem 0.5rem;
  list-style: none;
  margin: 0;
  padding: 0;
}
.flow__step {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.8rem;
  color: var(--muted, #5b636e);
}
.flow__marker {
  display: inline-grid;
  place-items: center;
  width: 1.25rem;
  height: 1.25rem;
  border-radius: 50%;
  border: 1px solid currentColor;
  font-size: 0.68rem;
}
.flow__step--done .flow__marker,
.flow__step--unreached-done .flow__marker {
  background: #1c6b39;
  border-color: #1c6b39;
  color: #fff;
}
.flow__step--active .flow__marker {
  background: #1c5bb8;
  border-color: #1c5bb8;
  color: #fff;
  box-shadow: 0 0 0 3px rgba(28, 91, 184, 0.18);
}
.flow__step--active {
  color: #1c5bb8;
  font-weight: 600;
}
.flow__step--aborted .flow__marker {
  background: #a11d1d;
  border-color: #a11d1d;
  color: #fff;
}
.flow__step--future {
  opacity: 0.55;
}
.flow__note {
  margin: 0.65rem 0 0;
  font-size: 0.8rem;
  color: var(--muted, #5b636e);
  line-height: 1.5;
}
</style>
