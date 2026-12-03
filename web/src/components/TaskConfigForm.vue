<script setup lang="ts">
import { reactive, ref, watch } from 'vue'

const props = defineProps<{
  isDemo: boolean
  /** Helper origin in use, '' means same-origin through the dev proxy. */
  helperBase: string
  /** True when a token is present; the value itself is never read back. */
  hasToken: boolean
  /**
   * Request/response callback: returns an error message or ''. Vue emits do not
   * return values, so this cannot be an @apply-settings event.
   */
  applySettings: (payload: { base: string; token: string }) => Promise<string> | string
}>()

const emit = defineEmits<{
  (event: 'clear-settings'): void
}>()

const settingsForm = reactive({ base: props.helperBase, token: '' })
const settingsOpen = ref(!props.hasToken && !props.isDemo)
const settingsError = ref('')

// A connection problem usually appears right after switching to the local
// helper, so open the connection panel when this component is already mounted.
watch(
  () => [props.hasToken, props.isDemo] as const,
  ([hasToken, isDemo]) => {
    if (!hasToken && !isDemo) settingsOpen.value = true
  },
)

async function applySettings(): Promise<void> {
  settingsError.value = await props.applySettings({
    base: settingsForm.base,
    token: settingsForm.token,
  })
  if (!settingsError.value) {
    settingsForm.token = ''
    settingsOpen.value = false
  }
}

function clearSettings(): void {
  settingsError.value = ''
  settingsForm.base = ''
  settingsForm.token = ''
  emit('clear-settings')
}
</script>

<template>
  <div class="cfg">
    <section class="cfg__group cfg__group--plain">
      <h3 class="cfg__legend">Helper 连接</h3>
      <p class="cfg__hint">
        只有地址与访问令牌存在浏览器；模型与 API 配置由 helper 的配置文件持有，
        不在此表单里输入密钥。
      </p>
      <p class="cfg__hint">
        开发/预览时请让这里留空并使用同源代理：helper 会拒绝它没有绑定的 Host，也拒绝跨源页面。
        绝对地址只适用于页面与 helper 同源部署。
      </p>
      <button
        type="button"
        class="cfg__toggle"
        :aria-expanded="settingsOpen"
        @click="settingsOpen = !settingsOpen"
      >
        {{ settingsOpen ? '收起连接设置' : hasToken ? '修改连接设置' : '设置地址与令牌' }}
      </button>

      <div v-if="settingsOpen" class="cfg__stack">
        <label class="cfg__row" for="cfg-base">
          <span class="cfg__label">helper 地址</span>
          <input
            id="cfg-base"
            v-model="settingsForm.base"
            type="url"
            autocomplete="off"
            spellcheck="false"
            placeholder="留空表示同源（经 dev/preview 代理）"
          />
        </label>
        <label class="cfg__row" for="cfg-token">
          <span class="cfg__label">访问令牌</span>
          <input
            id="cfg-token"
            v-model="settingsForm.token"
            type="password"
            autocomplete="off"
            spellcheck="false"
            :placeholder="hasToken ? '已保存，留空则不修改' : 'serve 启动时打印的令牌'"
          />
        </label>
        <div class="cfg__actions">
          <button type="button" class="cfg__btn" @click="applySettings">应用</button>
          <button v-if="hasToken" type="button" class="cfg__btn cfg__btn--quiet" @click="clearSettings">
            清除
          </button>
        </div>
        <p v-if="settingsError" class="cfg__err">{{ settingsError }}</p>
      </div>

      <p v-if="isDemo" class="cfg__hint">
        演示数据不发起任何请求；上面的设置只在切到「本地 helper」后生效。
      </p>
    </section>
  </div>
</template>

<style scoped>
.cfg {
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
  padding: 0.9rem;
}
.cfg__group {
  border: 1px solid var(--line, #e2e5ea);
  border-radius: 0.6rem;
  padding: 0.7rem 0.75rem 0.8rem;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.cfg__group--plain {
  border-style: dashed;
}
.cfg__legend {
  margin: 0;
  font-size: 0.84rem;
  font-weight: 600;
}
.cfg__row {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  font-size: 0.8rem;
}
.cfg__label {
  color: var(--muted, #5b636e);
}
.cfg input {
  font: inherit;
  font-size: 0.84rem;
  padding: 0.3rem 0.45rem;
  border-radius: 0.4rem;
  border: 1px solid var(--line, #e2e5ea);
  background: #fff;
  min-width: 0;
}
.cfg input:focus-visible,
.cfg button:focus-visible {
  outline: 2px solid #1c5bb8;
  outline-offset: 1px;
}
.cfg__err {
  margin: 0;
  font-size: 0.75rem;
  color: #a11d1d;
}
.cfg__hint {
  margin: 0;
  font-size: 0.74rem;
  color: var(--muted, #5b636e);
  line-height: 1.55;
}
.cfg__toggle {
  font: inherit;
  font-size: 0.76rem;
  align-self: flex-start;
  padding: 0.2rem 0;
  border: 0;
  background: none;
  color: #1c5bb8;
  cursor: pointer;
  text-decoration: underline;
}
.cfg__stack {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
  border-top: 1px dashed var(--line, #e2e5ea);
  padding-top: 0.55rem;
}
.cfg__actions {
  display: flex;
  gap: 0.4rem;
}
.cfg__btn {
  font: inherit;
  font-size: 0.78rem;
  padding: 0.28rem 0.7rem;
  border-radius: 0.4rem;
  border: 1px solid #16489a;
  background: #1c5bb8;
  color: #fff;
  cursor: pointer;
}
.cfg__btn--quiet {
  border-color: var(--line, #e2e5ea);
  background: #f7f8fa;
  color: inherit;
}
</style>
