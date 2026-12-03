<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import ArtifactPanel from './components/ArtifactPanel.vue'
import ConfigEditor from './components/ConfigEditor.vue'
import RunLauncher from './components/RunLauncher.vue'
import SessionEvents from './components/SessionEvents.vue'
import StatusBadge from './components/StatusBadge.vue'
import StatusFlow from './components/StatusFlow.vue'
import TaskConfigForm from './components/TaskConfigForm.vue'
import TaskList from './components/TaskList.vue'
import { useConsole } from './lib/console'
import { formatTime } from './lib/labels'
import { applySettings, clearSettings, hasToken, settings } from './settings'
import type { CreateRunInput } from './api/types'
import type { DataSourceMode, TaskStatus } from './lib/types'

type Tab = 'tasks' | 'config' | 'detail'

const consoleState = useConsole('demo')
const tab = ref<Tab>('detail')
const insertDraft = ref('')
const localDrafts = ref<string[]>([])
const demoStatus = ref<TaskStatus>('running')
const mocked = ref(settings.base)

const task = computed(() => consoleState.selected.value)
const events = computed(() => consoleState.events.value)
const tokenPresent = ref(hasToken())
const runnerExecution = computed(() => consoleState.health.value?.runner_execution === true)
const assetLimit = computed(() => consoleState.health.value?.asset_upload_bytes ?? 32 * 1024 * 1024)
const activeRun = computed(() =>
  consoleState.tasks.value.some(
    (item) =>
      item.execution === 'runner' && (item.status === 'queued' || item.status === 'running'),
  ),
)
const canCancel = computed(
  () =>
    task.value?.execution === 'runner' &&
    task.value.status === 'running' &&
    !task.value.cancelRequested,
)
const canResume = computed(
  () =>
    task.value?.execution === 'runner' &&
    (task.value.status === 'failed' ||
      task.value.status === 'cancelled' ||
      task.value.status === 'resumable'),
)

const demoStatusChoices: TaskStatus[] = [
  'queued',
  'running',
  'accepted',
  'failed',
  'cancelled',
  'resumable',
]

onMounted(async () => {
  await consoleState.init()
})

onBeforeUnmount(() => {
  consoleState.stopEvents()
})

async function changeMode(mode: DataSourceMode): Promise<void> {
  consoleState.setMode(mode)
  await consoleState.init()
}

async function onApplySettings(payload: { base: string; token: string }): Promise<string> {
  const message = applySettings(payload)
  tokenPresent.value = hasToken()
  mocked.value = settings.base
  if (message === '') await changeMode('local')
  return message
}

async function onClearSettings(): Promise<void> {
  clearSettings()
  tokenPresent.value = false
  mocked.value = ''
  await changeMode('demo')
}

async function onCreate(input: CreateRunInput): Promise<boolean> {
  const created = await consoleState.createTask(input)
  if (created) tab.value = 'detail'
  return created
}

function onCancel(): void {
  const id = task.value?.id
  if (id) void consoleState.cancelTask(id)
}

function onResume(): void {
  const id = task.value?.id
  if (id) void consoleState.resumeTask(id)
}

function refreshDetail(): void {
  void consoleState.refreshSelected()
}

function formatRatio(value: number | undefined): string {
  return typeof value === 'number' ? `${(value * 100).toFixed(3)}%` : '—'
}

function formatNumber(value: number | undefined): string {
  return typeof value === 'number' ? String(value) : '—'
}

function formatBool(value: boolean | undefined): string {
  if (value === undefined) return '—'
  return value ? 'true' : 'false'
}

async function onSelect(id: string): Promise<void> {
  tab.value = 'detail'
  await consoleState.selectTask(id)
}

function onLoadMore(): void {
  const id = task.value?.id
  if (id) void consoleState.loadEvents(id)
}

function insertMessage(): void {
  const text = insertDraft.value.trim()
  if (text === '') return
  localDrafts.value = [...localDrafts.value, text]
  insertDraft.value = ''
}

function applyDemoStatus(): void {
  consoleState.demoAdvance(demoStatus.value)
}
</script>

<template>
  <div class="app">
    <header class="app__bar">
      <div class="app__brand">
        <h1>compare-figure 控制台</h1>
        <span class="app__tag">本地优先 · 本地控制台</span>
      </div>

      <div class="app__controls">
        <div class="seg" role="group" aria-label="数据来源">
          <button
            type="button"
            class="seg__btn"
            :class="{ 'seg__btn--on': consoleState.mode.value === 'demo' }"
            :aria-pressed="consoleState.mode.value === 'demo'"
            @click="changeMode('demo')"
          >
            演示数据
          </button>
          <button
            type="button"
            class="seg__btn"
            :class="{ 'seg__btn--on': consoleState.mode.value === 'local' }"
            :aria-pressed="consoleState.mode.value === 'local'"
            @click="changeMode('local')"
          >
            本地 helper
          </button>
        </div>
        <span class="app__helper">
          {{ mocked || '同源 /api/v1' }}<template v-if="!tokenPresent"> · 无令牌</template>
        </span>
      </div>
    </header>

    <div v-if="consoleState.executionUnconfigured.value" class="app__banner app__banner--warn" role="status">
      <strong>execution = unconfigured</strong>
      ：当前 helper 未报告 runner 执行能力，只登记任务，不启动绘图、不调用模型；上传入口会保持不可用。
    </div>
    <div v-else-if="!consoleState.isDemo.value && runnerExecution" class="app__banner app__banner--demo" role="status">
      <strong>runner_execution = true</strong>
      ：上传参考图后会真实执行；helper 同一时间只允许一个活跃任务，可取消，失败/取消后可在原 workspace 继续。
    </div>
    <div v-if="consoleState.isDemo.value" class="app__banner app__banner--demo">
      演示数据：任务与事件均为合成示例，不来自任何真实运行，不上传文件，不发起请求。
    </div>

    <p v-if="consoleState.error.value" class="app__banner app__banner--err" role="alert">
      {{ consoleState.error.value }}
    </p>
    <p v-else-if="consoleState.notice.value" class="app__banner app__banner--ok" role="status">
      {{ consoleState.notice.value }}
    </p>

    <nav class="app__tabs" aria-label="视图切换">
      <button
        v-for="item in [
          { key: 'tasks' as Tab, label: '任务' },
          { key: 'config' as Tab, label: '新建 / 配置' },
          { key: 'detail' as Tab, label: '详情' },
        ]"
        :key="item.key"
        type="button"
        class="app__tab"
        :class="{ 'app__tab--on': tab === item.key }"
        :aria-current="tab === item.key ? 'page' : undefined"
        @click="tab = item.key"
      >
        {{ item.label }}
      </button>
    </nav>

    <main class="app__grid">
      <section class="app__col app__col--tasks" :class="{ 'app__col--hidden': tab !== 'tasks' }">
        <TaskList
          :tasks="consoleState.tasks.value"
          :selected-id="task?.id ?? null"
          :loading="consoleState.loading.value"
          @select="onSelect"
          @refresh="consoleState.refreshTasks()"
        />
      </section>

      <section class="app__col app__col--config" :class="{ 'app__col--hidden': tab !== 'config' }">
        <div class="app__card">
          <h2 class="app__card-title">新建绘图任务</h2>
          <RunLauncher
            :busy="consoleState.busy.value"
            :is-demo="consoleState.isDemo.value"
            :has-token="tokenPresent"
            :runner-execution="runnerExecution"
            :active-run="activeRun"
            :asset-limit="assetLimit"
            :upload-reference="consoleState.uploadReference"
            :create-task="onCreate"
          />
        </div>
        <div class="app__card">
          <TaskConfigForm
            :is-demo="consoleState.isDemo.value"
            :helper-base="mocked"
            :has-token="tokenPresent"
            :apply-settings="onApplySettings"
            @clear-settings="onClearSettings"
          />
        </div>
        <ConfigEditor :is-demo="consoleState.isDemo.value" :has-token="tokenPresent" />
      </section>

      <section class="app__col app__col--detail" :class="{ 'app__col--hidden': tab !== 'detail' }">
        <div v-if="!task" class="app__card app__placeholder">
          <h2>还没有选中任务</h2>
          <p>从「任务」里选一个，或在「新建」里上传参考图。演示模式已内置三个示例任务。</p>
          <p class="app__hint">
            后端契约：<code>POST /api/v1/assets</code>（单图 multipart）、<code>POST /api/v1/runs</code>
            （<code>asset_id/context/drawing_mode</code>）、<code>GET /api/v1/runs/{id}</code>、
            <code>POST /runs/{id}/cancel</code>、<code>POST /runs/{id}/resume</code>、
            <code>GET /api/v1/sessions/{id}/events</code>。
          </p>
        </div>

        <template v-else>
          <div class="app__card">
            <header class="app__taskhead">
              <div>
                <h2>{{ task.title }}</h2>
                <p class="app__taskmeta">
                  <code>{{ task.id }}</code>
                  <span>session {{ task.sessionId }}</span>
                  <span>更新 {{ formatTime(task.updatedAt) }}</span>
                  <span v-if="task.drawingMode">mode {{ task.drawingMode }}</span>
                  <span v-if="task.contextBytes !== undefined">context {{ task.contextBytes }} B</span>
                </p>
              </div>
              <div class="app__actions">
                <StatusBadge :status="task.status" :raw="task.rawStatus" />
                <span class="app__exec" :class="{ 'app__exec--warn': task.execution === 'unconfigured' }">
                  execution: {{ task.execution }}
                </span>
                <span v-if="task.cancelRequested" class="app__exec app__exec--warn">取消请求中</span>
                <button
                  v-if="canCancel"
                  type="button"
                  class="app__btn"
                  :disabled="consoleState.busy.value"
                  @click="onCancel"
                >
                  取消任务
                </button>
                <button
                  v-if="canResume"
                  type="button"
                  class="app__btn app__btn--primary"
                  :disabled="consoleState.busy.value || activeRun"
                  :title="activeRun ? '已有运行中的任务' : undefined"
                  @click="onResume"
                >
                  继续任务
                </button>
                <button type="button" class="app__btn app__btn--quiet" @click="refreshDetail">
                  刷新
                </button>
              </div>
            </header>

            <StatusFlow :status="task.status" />

            <div v-if="consoleState.isDemo.value" class="app__demobar">
              <label for="demo-status">演示：切换状态以检查状态流</label>
              <select id="demo-status" v-model="demoStatus">
                <option v-for="status in demoStatusChoices" :key="status" :value="status">{{ status }}</option>
              </select>
              <button type="button" @click="applyDemoStatus">应用</button>
              <span class="app__hint">仅修改本地演示数据，不写 helper 文件。</span>
            </div>
          </div>

          <div v-if="task.error || task.result" class="app__card app__result">
            <h3 class="app__result-title">执行结果</h3>
            <div v-if="task.error" class="app__result-error">
              <strong>{{ task.error.code }}</strong>
              <span>{{ task.error.message }}</span>
              <pre v-if="task.error.detail">{{ task.error.detail }}</pre>
            </div>
            <dl v-if="task.result" class="app__result-grid">
              <div><dt>ok</dt><dd>{{ formatBool(task.result.ok) }}</dd></div>
              <div><dt>submitted</dt><dd>{{ formatBool(task.result.submitted) }}</dd></div>
              <div>
                <dt>best_overlap</dt>
                <dd :title="task.result.best_overlap !== undefined ? String(task.result.best_overlap) : undefined">
                  {{ formatRatio(task.result.best_overlap) }}
                </dd>
              </div>
              <div>
                <dt>scale_dev</dt>
                <dd :title="task.result.scale_dev !== undefined ? String(task.result.scale_dev) : undefined">
                  {{ formatRatio(task.result.scale_dev) }}
                </dd>
              </div>
              <div><dt>uncertain</dt><dd>{{ formatBool(task.result.uncertain) }}</dd></div>
              <div><dt>accepted_as_is</dt><dd>{{ formatBool(task.result.accepted_as_is) }}</dd></div>
              <div><dt>submit_attempts</dt><dd>{{ formatNumber(task.result.submit_attempts) }}</dd></div>
              <div><dt>engine</dt><dd>{{ task.result.engine ?? '—' }}</dd></div>
              <div><dt>backend</dt><dd>{{ task.result.backend ?? '—' }}</dd></div>
              <div><dt>source_language</dt><dd>{{ task.result.source_language ?? '—' }}</dd></div>
              <div>
                <dt>contains_raster</dt>
                <dd>
                  {{ task.result.contains_raster ? `含局部位图 ${task.result.embedded_images?.length ?? 0} 个` : '否' }}
                </dd>
              </div>
            </dl>
            <div v-if="task.result?.embedded_images?.length" class="app__warnings">
              <strong>局部位图</strong>
              <ul>
                <li v-for="image in task.result.embedded_images" :key="image.artifact_id">
                  {{ image.name }}<template v-if="image.width_px && image.height_px">（{{ image.width_px }}×{{ image.height_px }}px）</template>
                </li>
              </ul>
            </div>
            <div v-if="task.result?.warnings?.length" class="app__warnings">
              <strong>warnings</strong>
              <ul>
                <li v-for="(warning, index) in task.result.warnings" :key="index">{{ warning }}</li>
              </ul>
            </div>
          </div>

          <ArtifactPanel :task="task" :is-demo="consoleState.isDemo.value" />

          <div class="app__card app__events-wrap">
            <SessionEvents
              :events="events"
              :loading="consoleState.loading.value"
              :session-id="task.sessionId"
              :stream-state="consoleState.streamState.value"
              :stream-detail="consoleState.streamDetail.value"
              @load-more="onLoadMore"
            />
            <form class="app__insert" @submit.prevent="insertMessage">
              <label for="insert-box">插入指示（仅本地草稿）</label>
              <textarea
                id="insert-box"
                v-model="insertDraft"
                rows="2"
                placeholder="只保存在本页，不追加到 helper 事件流，也不发送给模型。"
              />
              <button type="submit" :disabled="!insertDraft.trim()">保存草稿</button>
            </form>
            <ul v-if="localDrafts.length" class="app__drafts" aria-label="本地草稿">
              <li v-for="(draft, index) in localDrafts" :key="`${index}-${draft}`">
                <strong>本地草稿（未发送）</strong>{{ draft }}
              </li>
            </ul>
            <p class="app__hint">
              共 {{ events.length }} 条 helper 事件；本地草稿 {{ localDrafts.length }} 条，不属于真实事件流。
            </p>
          </div>
        </template>
      </section>
    </main>

    <footer class="app__foot">
      <span>local-first · 密钥只存在浏览器 · 执行在本机 helper</span>
      <span v-if="consoleState.health.value">
        helper: {{ consoleState.health.value.status }} /
        runner_execution={{ consoleState.health.value.runner_execution }}
      </span>
    </footer>
  </div>
</template>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  min-height: 100dvh;
}
.app__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  flex-wrap: wrap;
  padding: 0.7rem 1rem;
  border-bottom: 1px solid var(--line, #e2e5ea);
  background: var(--panel, #fff);
  position: sticky;
  top: 0;
  z-index: 5;
}
.app__brand {
  display: flex;
  align-items: baseline;
  gap: 0.6rem;
  flex-wrap: wrap;
}
.app__brand h1 {
  margin: 0;
  font-size: 1.02rem;
}
.app__tag {
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 999px;
  padding: 0.05rem 0.5rem;
}
.app__controls {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.app__helper {
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.seg {
  display: inline-flex;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.5rem;
  overflow: hidden;
}
.seg__btn {
  font: inherit;
  font-size: 0.78rem;
  padding: 0.3rem 0.65rem;
  border: 0;
  background: #f7f8fa;
  cursor: pointer;
}
.seg__btn--on {
  background: #1c5bb8;
  color: #fff;
}
.app__banner {
  margin: 0.6rem 1rem 0;
  padding: 0.45rem 0.7rem;
  border-radius: 0.45rem;
  font-size: 0.78rem;
  line-height: 1.55;
}
.app__banner--warn {
  background: #fff5e0;
  border: 1px solid #ecd39c;
  color: #8a5a00;
}
.app__banner--demo {
  background: #eef4ff;
  border: 1px solid #b6cdf3;
  color: #1c5bb8;
}
.app__banner--err {
  background: #fdecec;
  border: 1px solid #f0bcbc;
  color: #a11d1d;
}
.app__banner--ok {
  background: #e6f6ec;
  border: 1px solid #b3dfc4;
  color: #1c6b39;
}
.app__tabs {
  display: none;
  gap: 0.35rem;
  padding: 0.5rem 0.9rem 0;
}
.app__tab {
  font: inherit;
  font-size: 0.82rem;
  padding: 0.3rem 0.8rem;
  border-radius: 0.45rem 0.45rem 0 0;
  border: 1px solid var(--line, #e2e5ea);
  border-bottom: 0;
  background: #f2f4f7;
  cursor: pointer;
}
.app__tab--on {
  background: #fff;
  font-weight: 600;
}
.app__grid {
  flex: 1 1 auto;
  display: grid;
  grid-template-columns: 17rem minmax(0, 0.95fr) minmax(0, 1.2fr);
  gap: 0.9rem;
  padding: 0.9rem 1rem 1.2rem;
  align-items: start;
  min-height: 0;
}
.app__col {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
}
.app__col--tasks {
  position: sticky;
  top: 4.4rem;
  max-height: calc(100dvh - 5.5rem);
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  overflow: hidden;
}
.app__card {
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  background: var(--panel, #fff);
}
.app__card-title {
  margin: 0;
  font-size: 0.95rem;
  padding: 0.8rem 0.9rem 0;
}
.app__placeholder {
  padding: 1rem;
}
.app__placeholder h2 {
  margin: 0 0 0.4rem;
  font-size: 0.95rem;
}
.app__placeholder p {
  margin: 0 0 0.4rem;
  font-size: 0.82rem;
  color: var(--muted, #5b636e);
  line-height: 1.55;
}
.app__taskhead {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.7rem;
  flex-wrap: wrap;
  padding: 0.8rem 0.9rem 0.7rem;
}
.app__taskhead h2 {
  margin: 0 0 0.3rem;
  font-size: 1rem;
}
.app__taskmeta {
  margin: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 0.15rem 0.7rem;
  font-size: 0.74rem;
  color: var(--muted, #5b636e);
}
.app__actions {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
}
.app__exec {
  font-size: 0.72rem;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  color: var(--muted, #5b636e);
}
.app__exec--warn {
  color: #8a5a00;
}
.app__btn {
  font: inherit;
  font-size: 0.75rem;
  padding: 0.26rem 0.6rem;
  border-radius: 0.4rem;
  border: 1px solid #b3261e;
  background: #fff;
  color: #a11d1d;
  cursor: pointer;
}
.app__btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.app__btn--primary {
  border-color: #16489a;
  background: #1c5bb8;
  color: #fff;
}
.app__btn--quiet {
  border-color: var(--line, #e2e5ea);
  background: #f7f8fa;
  color: inherit;
}
.app__result {
  padding: 0.75rem 0.9rem 0.85rem;
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.app__result-title {
  margin: 0;
  font-size: 0.9rem;
}
.app__result-error {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  padding: 0.45rem 0.55rem;
  border-radius: 0.4rem;
  background: #fdecec;
  color: #8a1c1c;
  font-size: 0.78rem;
  line-height: 1.5;
}
.app__result-error pre {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 0.72rem;
}
.app__result-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
  gap: 0.35rem 0.6rem;
  margin: 0;
  font-size: 0.76rem;
}
.app__result-grid div {
  display: flex;
  justify-content: space-between;
  gap: 0.4rem;
  border-bottom: 1px dotted var(--line, #e2e5ea);
  padding-bottom: 0.15rem;
}
.app__result-grid dt {
  color: var(--muted, #5b636e);
}
.app__result-grid dd {
  margin: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  text-align: right;
  overflow-wrap: anywhere;
}
.app__warnings {
  font-size: 0.76rem;
  color: #7a4b00;
}
.app__warnings ul {
  margin: 0.2rem 0 0;
  padding-left: 1.1rem;
}
.app__card > .flow {
  margin: 0 0.9rem 0.9rem;
}
.app__demobar {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  flex-wrap: wrap;
  margin: 0 0.9rem 0.9rem;
  padding: 0.5rem 0.6rem;
  border: 1px dashed #cfd6e2;
  border-radius: 0.5rem;
  font-size: 0.76rem;
}
.app__demobar select,
.app__demobar button {
  font: inherit;
  font-size: 0.76rem;
  padding: 0.2rem 0.5rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #fff;
}
.app__demobar button {
  cursor: pointer;
  background: #f7f8fa;
}
.app__hint {
  margin: 0;
  font-size: 0.74rem;
  line-height: 1.55;
  color: var(--muted, #5b636e);
}
.app__events-wrap {
  padding: 0.7rem;
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
}
.app__insert {
  display: grid;
  grid-template-columns: 1fr max-content;
  gap: 0.35rem 0.5rem;
  align-items: end;
  font-size: 0.78rem;
}
.app__insert label {
  grid-column: 1 / -1;
  color: var(--muted, #5b636e);
}
.app__insert textarea {
  font: inherit;
  font-size: 0.8rem;
  padding: 0.35rem 0.45rem;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.4rem;
  resize: vertical;
  min-height: 2.4rem;
}
.app__insert button {
  font: inherit;
  font-size: 0.78rem;
  padding: 0.35rem 0.7rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #f7f8fa;
  cursor: pointer;
}
.app__insert button:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.app__drafts {
  list-style: none;
  margin: 0;
  padding: 0.45rem 0.55rem;
  border: 1px dashed var(--line, #e2e5ea);
  border-radius: 0.4rem;
  background: #f7f8fa;
  font-size: 0.76rem;
  line-height: 1.5;
}
.app__drafts li + li {
  margin-top: 0.35rem;
}
.app__drafts strong {
  margin-right: 0.35rem;
  font-weight: 600;
}
.app__foot {
  display: flex;
  flex-wrap: wrap;
  gap: 0.3rem 1rem;
  padding: 0.6rem 1rem 0.9rem;
  border-top: 1px solid var(--line, #e2e5ea);
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
}

/* Phone / tablet: single column with explicit tab switching. */
@media (max-width: 60rem) {
  .app__tabs {
    display: flex;
  }
  .app__grid {
    grid-template-columns: minmax(0, 1fr);
    padding: 0.7rem 0.7rem 1rem;
  }
  .app__col--tasks {
    position: static;
    max-height: 26rem;
  }
  .app__col--hidden {
    display: none;
  }
}

/* Wide desktop: all three columns visible; the tab bar is a phone affordance. */
@media (min-width: 60.01rem) {
  .app__col--hidden {
    display: flex;
  }
}
</style>
