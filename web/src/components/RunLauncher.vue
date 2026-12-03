<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import type { Asset, CreateRunInput, DrawingMode } from '../api/types'

const props = defineProps<{
  busy: boolean
  isDemo: boolean
  hasToken: boolean
  /** True when the helper reports runner_execution=true. */
  runnerExecution: boolean
  /** The helper allows only one active execution; disable a second create. */
  activeRun: boolean
  /** From health.asset_upload_bytes; fallback is applied by the parent. */
  assetLimit: number
  uploadReference: (file: File) => Promise<Asset>
  createTask: (input: CreateRunInput) => Promise<boolean>
}>()

const MAX_CONTEXT_BYTES = 64 * 1024
const ACCEPTED_TYPES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp'])
const MODES: ReadonlyArray<{ value: DrawingMode; label: string }> = [
  { value: 'luadraw', label: 'LuaDraw（默认）' },
  { value: 'mixed', label: 'mixed（按图选择）' },
  { value: 'latex', label: 'LaTeX 常规绘图' },
  { value: 'asymptote', label: 'Asymptote' },
]

const label = ref('')
const context = ref('')
const mode = ref<DrawingMode | ''>('')
const fileInput = ref<HTMLInputElement | null>(null)
const selectedFile = ref<File | null>(null)
const asset = ref<Asset | null>(null)
const previewUrl = ref('')
const uploading = ref(false)
const uploadError = ref('')
const formError = ref('')
const createdNotice = ref('')

const labelError = computed(() =>
  label.value.trim().length > 256 ? '标题不能超过 256 字符' : '',
)
const contextBytes = computed(() => new TextEncoder().encode(context.value).length)
const contextError = computed(() => {
  if (contextBytes.value > MAX_CONTEXT_BYTES) {
    return `上下文 ${formatBytes(contextBytes.value)} 超过 64 KiB 上限`
  }
  if (context.value.includes('\0')) return '上下文不能包含 NUL 字节'
  return ''
})
const canUpload = computed(
  () => !props.isDemo && props.hasToken && !props.busy && !uploading.value,
)
const canCreate = computed(() => {
  if (props.busy || labelError.value || contextError.value) return false
  if (props.isDemo) return true
  if (!props.runnerExecution) return props.hasToken // legacy register-only path
  return props.hasToken && asset.value !== null && !uploading.value && !props.activeRun
})

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`
}

function revokePreview(): void {
  if (previewUrl.value !== '') {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
}

function clearAsset(): void {
  revokePreview()
  selectedFile.value = null
  asset.value = null
  uploadError.value = ''
  if (fileInput.value) fileInput.value.value = ''
}

async function onFileChange(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  createdNotice.value = ''
  formError.value = ''
  uploadError.value = ''
  clearAsset()
  if (!ACCEPTED_TYPES.has(file.type)) {
    uploadError.value = '仅支持 PNG、JPEG、GIF 或 WebP 图片。'
    input.value = ''
    return
  }
  if (file.size > props.assetLimit) {
    uploadError.value = `图片 ${formatBytes(file.size)} 超过 helper 的 ${formatBytes(props.assetLimit)} 上限。`
    input.value = ''
    return
  }
  selectedFile.value = file
  previewUrl.value = URL.createObjectURL(file)
  uploading.value = true
  try {
    asset.value = await props.uploadReference(file)
  } catch (caught) {
    uploadError.value = caught instanceof Error ? caught.message : String(caught)
    revokePreview()
    selectedFile.value = null
  } finally {
    uploading.value = false
    input.value = ''
  }
}

function openPicker(): void {
  if (!canUpload.value) return
  fileInput.value?.click()
}

async function submit(): Promise<void> {
  if (!canCreate.value) return
  formError.value = ''
  createdNotice.value = ''
  const input: CreateRunInput = props.isDemo || !props.runnerExecution
    ? { label: label.value.trim() || undefined }
    : {
        label: label.value.trim() || undefined,
        asset_id: asset.value!.id,
        context: context.value === '' ? undefined : context.value,
        drawing_mode: mode.value === '' ? undefined : mode.value,
      }
  const ok = await props.createTask(input)
  if (!ok) {
    formError.value = '创建失败；具体错误见页面顶部提示。'
    return
  }
  createdNotice.value = props.runnerExecution
    ? '任务已提交；状态与结果见右侧详情。'
    : '任务已登记；当前 helper 未执行绘图。'
  label.value = ''
}

onBeforeUnmount(revokePreview)
</script>

<template>
  <div class="launch">
    <p v-if="isDemo" class="launch__hint">
      演示数据不发起请求，只登记一条本地任务；切到「本地 helper」后可上传参考图并真实执行。
    </p>

    <template v-else>
      <div v-if="!hasToken" class="launch__notice launch__notice--warn">
        先在下方「Helper 连接」填入 serve 打印的访问令牌，再上传参考图。
      </div>
      <div v-else-if="!runnerExecution" class="launch__notice launch__notice--warn">
        helper 未报告 <code>runner_execution=true</code>：本页只提交 legacy <code>{ label }</code>，
        不会上传或开始绘图。
      </div>

      <div v-if="runnerExecution" class="launch__upload">
        <input
          ref="fileInput"
          class="launch__file"
          type="file"
          accept="image/png,image/jpeg,image/gif,image/webp"
          :disabled="!canUpload"
          @change="onFileChange"
        />
        <div v-if="!previewUrl" class="launch__drop">
          <button type="button" class="launch__btn" :disabled="!canUpload" @click="openPicker">
            {{ uploading ? '上传中…' : '选择参考图' }}
          </button>
          <span class="launch__hint">
            PNG / JPEG / GIF / WebP，≤ {{ formatBytes(assetLimit) }}；上传后由 helper 完整解码。
          </span>
        </div>
        <div v-else class="launch__preview">
          <img :src="previewUrl" alt="参考图预览" class="launch__thumb" />
          <div class="launch__meta">
            <strong>{{ selectedFile?.name }}</strong>
            <span v-if="uploading">上传并解码中…</span>
            <span v-else-if="asset">
              {{ asset.width }}×{{ asset.height }} · {{ formatBytes(asset.bytes) }} ·
              <code>{{ asset.mime }}</code>
            </span>
            <span v-if="asset" class="launch__hash">sha256 {{ asset.sha256.slice(0, 12) }}…</span>
            <button type="button" class="launch__link" :disabled="uploading" @click="clearAsset">
              移除
            </button>
          </div>
        </div>
        <p v-if="uploadError" class="launch__err">{{ uploadError }}</p>
      </div>
    </template>

    <label class="launch__row" for="run-label">
      <span class="launch__label">标题（可留空）</span>
      <input
        id="run-label"
        v-model="label"
        type="text"
        maxlength="256"
        autocomplete="off"
        placeholder="例如：图 6.9 重绘"
      />
    </label>
    <p v-if="labelError" class="launch__err">{{ labelError }}</p>

    <template v-if="!isDemo && runnerExecution">
      <label class="launch__row" for="run-mode">
        <span class="launch__label">绘图策略</span>
        <select id="run-mode" v-model="mode">
          <option value="">跟随 helper 配置（缺省 LuaDraw）</option>
          <option v-for="item in MODES" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </select>
      </label>
      <label class="launch__row" for="run-context">
        <span class="launch__label">
          绘图上下文（可选，{{ contextBytes }} / 65536 字节）
        </span>
        <textarea
          id="run-context"
          v-model="context"
          rows="3"
          placeholder="例如：保留原图尺寸，标出球柱交线；不要把辅助线画进最终稿。"
        />
      </label>
      <p v-if="contextError" class="launch__err">{{ contextError }}</p>
    </template>

    <p v-if="activeRun" class="launch__notice">
      已有运行中的绘图任务。helper 全局只允许一个活跃执行；请先等待完成或取消。
    </p>
    <p v-if="!isDemo && runnerExecution && !asset && !uploading" class="launch__hint">
      真实执行必须先上传一张参考图；预检通过后才会创建 <code>execution=runner</code> 的任务。
    </p>

    <button type="button" class="launch__submit" :disabled="!canCreate" @click="submit">
      {{
        busy
          ? '提交中…'
          : isDemo
            ? '登记演示任务'
            : runnerExecution
              ? activeRun
                ? '已有运行中任务'
                : uploading
                  ? '等待上传…'
                  : '上传并开始绘图'
              : '登记任务'
      }}
    </button>
    <p v-if="formError" class="launch__err">{{ formError }}</p>
    <p v-if="createdNotice" class="launch__ok">{{ createdNotice }}</p>
    <p v-if="!isDemo && runnerExecution" class="launch__hint">
      创建请求会先同步执行 runner 预检（不调用模型，最长约 60 秒）；预检失败不会产生任务记录。
    </p>
  </div>
</template>

<style scoped>
.launch {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  padding: 0.9rem;
}
.launch__hint {
  margin: 0;
  font-size: 0.74rem;
  color: var(--muted, #5b636e);
  line-height: 1.55;
}
.launch__notice {
  margin: 0;
  padding: 0.4rem 0.55rem;
  border-radius: 0.4rem;
  background: #f2f6fc;
  color: #24476f;
  font-size: 0.76rem;
  line-height: 1.5;
}
.launch__notice--warn {
  background: #fff6e6;
  color: #7a4b00;
}
.launch__upload {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}
.launch__file {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}
.launch__drop {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.55rem;
  border: 1px dashed var(--line, #d7dce3);
  border-radius: 0.5rem;
  padding: 0.55rem;
}
.launch__preview {
  display: flex;
  gap: 0.6rem;
  align-items: flex-start;
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.5rem;
  padding: 0.5rem;
}
.launch__thumb {
  width: 84px;
  height: 84px;
  object-fit: contain;
  border-radius: 0.35rem;
  background: #f5f6f8;
  flex: none;
}
.launch__meta {
  display: flex;
  flex-direction: column;
  gap: 0.18rem;
  min-width: 0;
  font-size: 0.76rem;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.launch__hash {
  color: var(--muted, #5b636e);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.7rem;
}
.launch__row {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  font-size: 0.8rem;
}
.launch__label {
  color: var(--muted, #5b636e);
}
.launch input,
.launch select,
.launch textarea {
  font: inherit;
  font-size: 0.84rem;
  padding: 0.3rem 0.45rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #fff;
  min-width: 0;
}
.launch textarea {
  resize: vertical;
  line-height: 1.5;
}
.launch input:focus-visible,
.launch select:focus-visible,
.launch textarea:focus-visible,
.launch button:focus-visible {
  outline: 2px solid #1c5bb8;
  outline-offset: 1px;
}
.launch__btn,
.launch__submit {
  font: inherit;
  font-size: 0.82rem;
  padding: 0.32rem 0.7rem;
  border-radius: 0.4rem;
  border: 1px solid #16489a;
  background: #1c5bb8;
  color: #fff;
  cursor: pointer;
}
.launch__submit {
  font-size: 0.88rem;
  font-weight: 600;
  padding: 0.5rem 0.8rem;
  border-radius: 0.5rem;
}
.launch__btn:disabled,
.launch__submit:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.launch__link {
  align-self: flex-start;
  padding: 0;
  border: 0;
  background: none;
  color: #1c5bb8;
  font: inherit;
  font-size: 0.74rem;
  text-decoration: underline;
  cursor: pointer;
}
.launch__err {
  margin: 0;
  font-size: 0.75rem;
  color: #a11d1d;
  line-height: 1.5;
}
.launch__ok {
  margin: 0;
  font-size: 0.75rem;
  color: #1d6b37;
  line-height: 1.5;
}
@media (max-width: 520px) {
  .launch__preview {
    flex-direction: column;
  }
  .launch__thumb {
    width: 100%;
    height: 150px;
  }
}
</style>
