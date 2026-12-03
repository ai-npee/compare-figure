<script setup lang="ts">
import { computed, ref } from 'vue'
import { fetchArtifact, MAX_TEXT_ARTIFACT_BYTES } from '../api/client'
import type { Artifact } from '../api/types'
import type { TaskDetail } from '../lib/types'

const props = defineProps<{
  task: TaskDetail | null
  /** Artifact bytes are Bearer-guarded; demo mode has none to fetch. */
  isDemo: boolean
}>()

const loadingId = ref('')
const error = ref('')
const textPreview = ref<{ id: string; name: string; body: string; truncated: boolean } | null>(null)
const objectUrl = ref<{ id: string; url: string; name: string } | null>(null)

const TEXT_SUFFIXES = ['.tex', '.lua', '.txt', '.md', '.json', '.log']

function isText(name: string): boolean {
  const lower = name.toLowerCase()
  return TEXT_SUFFIXES.some((suffix) => lower.endsWith(suffix))
}

function isImage(name: string): boolean {
  return /\.(png|jpe?g|svg|webp)$/i.test(name)
}

const artifacts = computed<Artifact[]>(() => props.task?.artifacts ?? [])

function release(): void {
  if (objectUrl.value) URL.revokeObjectURL(objectUrl.value.url)
  objectUrl.value = null
}

async function open(artifact: Artifact): Promise<void> {
  const task = props.task
  if (!task || props.isDemo) return
  error.value = ''
  if (objectUrl.value?.id === artifact.id) {
    release()
    return
  }
  loadingId.value = artifact.id
  try {
    const blob = await fetchArtifact(task.sessionId, artifact)
    release()
    if (isImage(artifact.name)) {
      objectUrl.value = { id: artifact.id, url: URL.createObjectURL(blob), name: artifact.name }
      textPreview.value = null
      return
    }
    if (isText(artifact.name)) {
      const slice = blob.slice(0, MAX_TEXT_ARTIFACT_BYTES)
      const body = await slice.text()
      textPreview.value = {
        id: artifact.id,
        name: artifact.name,
        body,
        truncated: blob.size > MAX_TEXT_ARTIFACT_BYTES,
      }
      return
    }
    // Unknown binary: offer a download instead of guessing how to render it.
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = artifact.name
    anchor.click()
    URL.revokeObjectURL(url)
  } catch (caught) {
    error.value = caught instanceof Error ? caught.message : String(caught)
  } finally {
    loadingId.value = ''
  }
}
</script>

<template>
  <section class="art" aria-label="产物">
    <header class="art__head">
      <h3>产物</h3>
      <span class="art__meta">
        {{ isDemo ? '演示：无真实字节' : '经 Bearer 鉴权按需读取，不预加载' }}
      </span>
    </header>

    <p v-if="!task" class="art__empty">选择任务后显示其产物。</p>
    <p v-else-if="artifacts.length === 0" class="art__empty">
      helper 尚未为该任务报告任何产物。只有执行成功的任务才会登记可交付文件；登记型任务没有产物。
    </p>

    <ul v-else class="art__list">
      <li v-for="artifact in artifacts" :key="artifact.id" class="art__item">
        <div class="art__row">
          <span class="art__name">{{ artifact.name }}</span>
          <button
            type="button"
            class="art__btn"
            :disabled="isDemo || loadingId === artifact.id"
            @click="open(artifact)"
          >
            {{ loadingId === artifact.id ? '读取中…' : objectUrl?.id === artifact.id ? '关闭预览' : '查看' }}
          </button>
        </div>
        <p class="art__id">{{ artifact.id }}</p>
      </li>
    </ul>

    <p v-if="error" class="art__err">{{ error }}</p>

    <figure v-if="textPreview" class="art__preview">
      <figcaption>
        {{ textPreview.name }}
        <span v-if="textPreview.truncated">（已截断）</span>
      </figcaption>
      <pre>{{ textPreview.body }}</pre>
    </figure>

    <figure v-if="objectUrl" class="art__preview">
      <figcaption>{{ objectUrl.name }}</figcaption>
      <img :src="objectUrl.url" :alt="objectUrl.name" />
    </figure>

    <p class="art__caveat">
      产物路径不会通过 HTTP 暴露，只有不透明 id 与文件名；本页不缓存字节，关闭预览即释放。
      <span v-if="task && task.execution === 'unconfigured'">当前任务的 execution 为 unconfigured。</span>
    </p>
  </section>
</template>

<style scoped>
.art {
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  background: var(--panel, #fff);
  padding: 0.7rem 0.8rem 0.8rem;
}
.art__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
  margin-bottom: 0.5rem;
}
.art__head h3 {
  margin: 0;
  font-size: 0.9rem;
}
.art__meta {
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
}
.art__empty {
  margin: 0.4rem 0;
  font-size: 0.8rem;
  line-height: 1.5;
  color: var(--muted, #5b636e);
}
.art__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}
.art__item {
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.45rem;
  padding: 0.4rem 0.55rem;
  background: #fcfcfd;
}
.art__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}
.art__name {
  font-size: 0.82rem;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.art__btn {
  font: inherit;
  font-size: 0.75rem;
  padding: 0.18rem 0.55rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #f7f8fa;
  cursor: pointer;
  white-space: nowrap;
}
.art__btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.art__id {
  margin: 0.15rem 0 0;
  font-size: 0.7rem;
  color: var(--muted, #5b636e);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.art__err {
  margin: 0.5rem 0 0;
  font-size: 0.76rem;
  color: #a11d1d;
}
.art__preview {
  margin: 0.6rem 0 0;
}
.art__preview figcaption {
  font-size: 0.74rem;
  color: var(--muted, #5b636e);
  margin-bottom: 0.25rem;
}
.art__preview pre {
  margin: 0;
  max-height: 18rem;
  overflow: auto;
  padding: 0.5rem 0.6rem;
  background: #f6f7f9;
  border-radius: 0.4rem;
  font-size: 0.74rem;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}
.art__preview img {
  max-width: 100%;
  height: auto;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.4rem;
  background: repeating-linear-gradient(45deg, #f2f4f7, #f2f4f7 6px, #eceef2 6px, #eceef2 12px);
}
.art__caveat {
  margin: 0.6rem 0 0;
  font-size: 0.72rem;
  line-height: 1.5;
  color: var(--muted, #5b636e);
}
</style>
