<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ApiError, readConfig, writeConfig } from '../api/client'
import type { ConfigView } from '../api/types'
import {
  API_PROTOCOLS,
  DRAWING_MODES,
  MAX_CONFIG_BYTES,
  SECRET_PLACEHOLDER,
  buildConfig,
  cloneConfig,
  configByteLength,
  emptyModelForm,
  extractModelForm,
  hasModelRegistry,
  keyState,
  parseConfigJSON,
  prettyConfig,
  validateModelForm,
  type ModelForm,
} from '../lib/config'

const props = defineProps<{
  /** Demo fixtures never read or write the helper config file. */
  isDemo: boolean
  /** Config endpoints require the per-startup Bearer token. */
  hasToken: boolean
}>()

const view = ref<ConfigView | null>(null)
const config = ref<Record<string, unknown>>({})
const form = reactive<ModelForm>(emptyModelForm())
const mode = ref<'form' | 'json'>('form')
const jsonText = ref('')
const secretInput = ref('')
const clearKey = ref(false)
const loading = ref(false)
const saving = ref(false)
const loadedOnce = ref(false)
const error = ref('')
const notice = ref('')
const conflict = ref(false)
const jsonError = ref('')

const canUse = computed(() => !props.isDemo && props.hasToken)
const exists = computed(() => view.value?.exists ?? false)
const revision = computed(() => view.value?.revision ?? '')
const revisionShort = computed(() => (revision.value === '' ? '（新文件）' : `${revision.value.slice(0, 12)}…`))
const storedKey = computed(() => keyState(config.value) === 'stored')
const registry = computed(() => hasModelRegistry(config.value))
const unknownApi = computed(() =>
  form.api !== '' && !(API_PROTOCOLS as readonly string[]).includes(form.api) ? form.api : '',
)
const unknownDrawingMode = computed(() =>
  form.drawingMode !== '' && !(DRAWING_MODES as readonly string[]).includes(form.drawingMode)
    ? form.drawingMode
    : '',
)
const secretPlaceholder = computed(() => {
  if (clearKey.value) return '保存后清除已保存的 api_key'
  if (storedKey.value) return `已保存 ${SECRET_PLACEHOLDER}；留空保持`
  return '未设置；输入新密钥（不回显、不落浏览器存储）'
})

function describe(caught: unknown): string {
  if (caught instanceof ApiError) return caught.message
  return caught instanceof Error ? caught.message : String(caught)
}

function applyView(next: ConfigView): void {
  view.value = next
  config.value = cloneConfig(next.config)
  Object.assign(form, extractModelForm(next.config))
  jsonText.value = prettyConfig(next.config)
  secretInput.value = ''
  clearKey.value = false
  jsonError.value = ''
  conflict.value = false
  loadedOnce.value = true
}

function reset(message = ''): void {
  view.value = null
  config.value = {}
  Object.assign(form, emptyModelForm())
  jsonText.value = ''
  secretInput.value = ''
  clearKey.value = false
  loadedOnce.value = false
  error.value = message
  notice.value = ''
  conflict.value = false
}

async function load(): Promise<void> {
  if (!canUse.value || loading.value || saving.value) return
  loading.value = true
  error.value = ''
  notice.value = ''
  conflict.value = false
  try {
    const next = await readConfig()
    applyView(next)
    notice.value = next.exists ? '已读取本地配置。' : '配置文件尚不存在；保存后会创建。'
  } catch (caught) {
    error.value = `读取配置失败：${describe(caught)}`
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.isDemo, props.hasToken] as const,
  (current, previous) => {
    const demo = current[0]
    const token = current[1]
    if (!token) {
      // Drop cached bytes when the token is cleared or replaced.
      if (previous?.[1]) reset()
      return
    }
    if (demo) return
    const enteredLocal = previous !== undefined && previous[0] && !demo
    if (!loadedOnce.value || enteredLocal || (previous && previous[1] !== token)) void load()
  },
  { immediate: true },
)

function switchMode(next: 'form' | 'json'): void {
  if (next === mode.value) return
  error.value = ''
  jsonError.value = ''
  if (next === 'json') {
    if (secretInput.value.trim() !== '' || clearKey.value) {
      error.value = '请先保存或放弃已输入的密钥，再切换到 JSON 编辑。'
      return
    }
    // Project the current form so JSON starts from exactly what would be saved.
    try {
      config.value = buildConfig(config.value, form, { apiKeyInput: '', clearKey: false })
      jsonText.value = prettyConfig(config.value)
    } catch (caught) {
      error.value = describe(caught)
      return
    }
  } else {
    const parsed = parseConfigJSON(jsonText.value)
    if (!parsed.ok) {
      jsonError.value = parsed.error
      return
    }
    config.value = parsed.value
    Object.assign(form, extractModelForm(parsed.value))
    secretInput.value = ''
    clearKey.value = false
  }
  mode.value = next
}

function formatJson(): void {
  const parsed = parseConfigJSON(jsonText.value)
  if (!parsed.ok) {
    jsonError.value = parsed.error
    return
  }
  jsonError.value = ''
  jsonText.value = prettyConfig(parsed.value)
  notice.value = 'JSON 已格式化。'
}

function checkJson(): void {
  const parsed = parseConfigJSON(jsonText.value)
  jsonError.value = parsed.ok ? '' : parsed.error
  if (parsed.ok) notice.value = 'JSON 结构有效（保存时仍会执行 CAS 校验）。'
}

function onClearKeyChange(): void {
  if (clearKey.value) secretInput.value = ''
}

async function save(): Promise<void> {
  if (!canUse.value || saving.value) return
  error.value = ''
  notice.value = ''
  jsonError.value = ''
  conflict.value = false

  let payload: Record<string, unknown>
  if (mode.value === 'form') {
    const invalid = validateModelForm(form)
    if (invalid) {
      error.value = invalid
      return
    }
    payload = buildConfig(config.value, form, {
      apiKeyInput: secretInput.value,
      clearKey: clearKey.value,
    })
  } else {
    const parsed = parseConfigJSON(jsonText.value)
    if (!parsed.ok) {
      jsonError.value = parsed.error
      return
    }
    payload = parsed.value
  }
  if (configByteLength(payload) > MAX_CONFIG_BYTES) {
    error.value = '配置超过 helper 的 1 MiB 上限，未发送。'
    return
  }

  saving.value = true
  const previousMode = mode.value
  try {
    const next = await writeConfig(payload, revision.value)
    applyView(next)
    if (previousMode === 'json') mode.value = 'json'
    notice.value = '配置已保存；revision 已更新，旧页面需重新读取后才能再次保存。'
  } catch (caught) {
    if (caught instanceof ApiError && caught.code === 'revision_conflict') {
      conflict.value = true
      error.value = '配置已被其他页面或进程修改，本地修改没有保存。请先重新读取再合并。'
    } else {
      error.value = `保存失败：${describe(caught)}`
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="cfgedit" aria-label="runner 配置">
    <header class="cfgedit__head">
      <h3>Runner 配置</h3>
      <span v-if="view" class="cfgedit__meta">
        revision <code>{{ revisionShort }}</code> · {{ exists ? '文件存在' : '文件不存在' }}
      </span>
    </header>

    <p v-if="isDemo" class="cfgedit__note">
      演示模式不读取 helper 配置。切到「本地 helper」并填写令牌后可编辑。
    </p>
    <p v-else-if="!hasToken" class="cfgedit__note">
      尚未设置访问令牌。请先在「Helper 连接」里填写 <code>serve</code> 启动时打印的 token。
    </p>
    <p v-else-if="loading" class="cfgedit__note">读取配置中…</p>
    <template v-else>
      <p class="cfgedit__note">
        配置路径由 <code>serve --config</code> 固定，网页不能选择路径。GET 会把密钥及名称含
        key/token/secret 等字样的字段显示为 <code>{{ SECRET_PLACEHOLDER }}</code>；密钥输入框只写，
        留空保持原值。保存使用 revision CAS，409 时不会覆盖。
      </p>

      <div class="cfgedit__toolbar">
        <button type="button" class="cfgedit__btn" :disabled="loading || saving" @click="load">
          放弃本地修改并重新读取
        </button>
        <span v-if="conflict" class="cfgedit__conflict">revision 冲突：请重新读取</span>
      </div>
      <p v-if="!exists" class="cfgedit__hint">
        当前没有配置文件（revision 为空）。第一次保存会创建由 helper 配置权限保护的新文件。
      </p>

      <div class="cfgedit__modes" role="tablist" aria-label="配置编辑模式">
        <button
          type="button"
          role="tab"
          class="cfgedit__mode"
          :class="{ 'cfgedit__mode--on': mode === 'form' }"
          :aria-selected="mode === 'form'"
          @click="switchMode('form')"
        >
          表单
        </button>
        <button
          type="button"
          role="tab"
          class="cfgedit__mode"
          :class="{ 'cfgedit__mode--on': mode === 'json' }"
          :aria-selected="mode === 'json'"
          @click="switchMode('json')"
        >
          JSON 高级编辑
        </button>
      </div>

      <p v-if="registry && mode === 'form'" class="cfgedit__warn">
        检测到 <code>models</code> registry。表单只编辑顶层模型字段；registry 条目请切到 JSON 编辑，避免混用两种配置结构。
      </p>

      <form v-if="mode === 'form'" class="cfgedit__form" novalidate @submit.prevent="save" @input="error = ''">
        <div class="cfgedit__grid">
          <label class="cfgedit__field">
            <span>模型</span>
            <input v-model="form.model" type="text" autocomplete="off" spellcheck="false" placeholder="例如 gpt-6.1-sol" />
          </label>
          <label class="cfgedit__field">
            <span>Base URL</span>
            <input v-model="form.baseUrl" type="url" autocomplete="off" spellcheck="false" placeholder="https://api.example.com/v1" />
          </label>
          <label class="cfgedit__field">
            <span>API 协议</span>
            <select v-model="form.api">
              <option value="">继承默认（openai）</option>
              <option v-for="protocol in API_PROTOCOLS" :key="protocol" :value="protocol">{{ protocol }}</option>
              <option v-if="unknownApi" :value="unknownApi">{{ unknownApi }}（当前值，保留）</option>
            </select>
          </label>
          <label class="cfgedit__field">
            <span>密钥环境变量</span>
            <input v-model="form.apiKeyEnv" type="text" autocomplete="off" spellcheck="false" placeholder="OPENAI_API_KEY" />
          </label>
          <label class="cfgedit__field cfgedit__field--wide">
            <span>API Key（只写）</span>
            <input
              v-model="secretInput"
              type="password"
              autocomplete="off"
              spellcheck="false"
              :disabled="clearKey"
              :placeholder="secretPlaceholder"
              @input="clearKey = false"
            />
          </label>
          <label v-if="storedKey" class="cfgedit__check">
            <input v-model="clearKey" type="checkbox" @change="onClearKeyChange" />
            <span>保存时清除已保存的 api_key</span>
          </label>
          <label class="cfgedit__field">
            <span>API 超时（秒）</span>
            <input v-model="form.apiTimeout" type="number" min="1" step="1" inputmode="numeric" placeholder="180" />
          </label>
          <label class="cfgedit__field">
            <span>stream</span>
            <select v-model="form.stream">
              <option value="">继承默认</option>
              <option value="true">true</option>
              <option value="false">false</option>
            </select>
          </label>
          <label class="cfgedit__field">
            <span>绘图模式</span>
            <select v-model="form.drawingMode">
              <option value="">继承默认（luadraw）</option>
              <option v-for="drawingMode in DRAWING_MODES" :key="drawingMode" :value="drawingMode">
                {{ drawingMode }}
              </option>
              <option v-if="unknownDrawingMode" :value="unknownDrawingMode">
                {{ unknownDrawingMode }}（当前值，保留）
              </option>
            </select>
          </label>
        </div>
        <p class="cfgedit__hint">
          本表单只改顶层模型字段与 <code>drawing.mode</code>；session/view/compile/docs 等未知字段原样保留。真实密钥只在本次保存请求里出现，浏览器存储不保存它。
        </p>
        <div class="cfgedit__actions">
          <button type="submit" class="cfgedit__btn cfgedit__btn--primary" :disabled="saving">
            {{ saving ? '保存中…' : exists ? '保存配置（CAS）' : '创建并保存配置' }}
          </button>
        </div>
      </form>

      <form v-else class="cfgedit__form" novalidate @submit.prevent="save" @input="error = ''">
        <label class="cfgedit__field">
          <span>完整配置 JSON</span>
          <textarea v-model="jsonText" class="cfgedit__json" rows="16" spellcheck="false" @input="jsonError = ''" />
        </label>
        <div class="cfgedit__actions">
          <button type="button" class="cfgedit__btn" @click="formatJson">格式化</button>
          <button type="button" class="cfgedit__btn" @click="checkJson">校验 JSON</button>
          <button type="submit" class="cfgedit__btn cfgedit__btn--primary" :disabled="saving">
            {{ saving ? '保存中…' : exists ? '保存 JSON（CAS）' : '创建并保存 JSON' }}
          </button>
        </div>
        <p class="cfgedit__hint">
          敏感字段已脱敏为 <code>{{ SECRET_PLACEHOLDER }}</code>；原样保留时 helper 会恢复真实值。删除密钥键或写成空字符串会清除密钥。不要在公开截图或日志里粘贴真实密钥。
        </p>
      </form>

      <p v-if="error" class="cfgedit__err" role="alert">{{ error }}</p>
      <p v-else-if="notice" class="cfgedit__ok" role="status">{{ notice }}</p>
      <p v-if="jsonError" class="cfgedit__err">{{ jsonError }}</p>
    </template>
  </section>
</template>

<style scoped>
.cfgedit {
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  background: var(--panel, #fff);
  padding: 0.75rem 0.85rem 0.85rem;
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.cfgedit__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.cfgedit__head h3 {
  margin: 0;
  font-size: 0.9rem;
  font-weight: 600;
}
.cfgedit__meta {
  font-size: 0.72rem;
  color: var(--muted, #5b636e);
}
.cfgedit__meta code,
.cfgedit__note code,
.cfgedit__hint code,
.cfgedit__warn code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.94em;
}
.cfgedit__note,
.cfgedit__hint,
.cfgedit__warn,
.cfgedit__err,
.cfgedit__ok,
.cfgedit__conflict {
  margin: 0;
  font-size: 0.74rem;
  line-height: 1.55;
  color: var(--muted, #5b636e);
}
.cfgedit__warn {
  color: #8a5a00;
  background: #fff5e0;
  border: 1px solid #ecd39c;
  border-radius: 0.4rem;
  padding: 0.35rem 0.5rem;
}
.cfgedit__err,
.cfgedit__conflict {
  color: #a11d1d;
}
.cfgedit__ok {
  color: #1c6b39;
}
.cfgedit__toolbar {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.cfgedit__modes {
  display: inline-flex;
  align-self: flex-start;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.45rem;
  overflow: hidden;
}
.cfgedit__mode {
  font: inherit;
  font-size: 0.76rem;
  padding: 0.28rem 0.7rem;
  border: 0;
  background: #f7f8fa;
  cursor: pointer;
}
.cfgedit__mode--on {
  background: #1c5bb8;
  color: #fff;
}
.cfgedit__form {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}
.cfgedit__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem 0.6rem;
}
.cfgedit__field {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  font-size: 0.78rem;
  min-width: 0;
}
.cfgedit__field--wide {
  grid-column: 1 / -1;
}
.cfgedit__check {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.76rem;
  color: #8a5a00;
}
.cfgedit input,
.cfgedit select,
.cfgedit textarea {
  font: inherit;
  font-size: 0.8rem;
  padding: 0.3rem 0.45rem;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.4rem;
  background: #fff;
  min-width: 0;
  color: inherit;
}
.cfgedit input:focus-visible,
.cfgedit select:focus-visible,
.cfgedit textarea:focus-visible,
.cfgedit button:focus-visible {
  outline: 2px solid #1c5bb8;
  outline-offset: 1px;
}
.cfgedit__json {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.74rem;
  line-height: 1.5;
  resize: vertical;
  min-height: 14rem;
}
.cfgedit__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  align-items: center;
}
.cfgedit__btn {
  font: inherit;
  font-size: 0.78rem;
  padding: 0.28rem 0.7rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #f7f8fa;
  color: inherit;
  cursor: pointer;
}
.cfgedit__btn--primary {
  border-color: #16489a;
  background: #1c5bb8;
  color: #fff;
}
.cfgedit__btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
@media (max-width: 34rem) {
  .cfgedit__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
