<script setup lang="ts">
import { computed } from 'vue'
import { STATUS_LABELS } from '../lib/labels'
import type { TaskStatus } from '../lib/types'

const props = withDefaults(
  defineProps<{
    /** Normalized state; `unknown` means the helper reported something new. */
    status: TaskStatus | 'unknown'
    /** Raw status string, shown verbatim when `status` is unknown. */
    raw?: string
    /** Use the compact chip style inside dense rows. */
    compact?: boolean
  }>(),
  { compact: false, raw: '' },
)

const label = computed(() =>
  props.status === 'unknown' ? (props.raw || '未知状态') : STATUS_LABELS[props.status],
)
const chipStatus = computed(() => (props.status === 'unknown' ? 'unknown' : props.status))
</script>

<template>
  <span
    class="chip"
    :class="[`chip--${chipStatus}`, { 'chip--compact': compact }]"
    :title="label"
  >
    <span class="chip__dot" aria-hidden="true" />
    {{ label }}
  </span>
</template>

<style scoped>
.chip {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.15rem 0.55rem;
  border-radius: 999px;
  border: 1px solid var(--chip-border, #c8ccd4);
  background: var(--chip-bg, #f2f4f7);
  color: var(--chip-fg, #2b3038);
  font-size: 0.78rem;
  line-height: 1.5;
  white-space: nowrap;
}
.chip--compact {
  padding: 0.05rem 0.4rem;
  font-size: 0.72rem;
}
.chip__dot {
  width: 0.42rem;
  height: 0.42rem;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.75;
}
.chip--queued {
  --chip-bg: #eef1f6;
  --chip-fg: #4a5568;
  --chip-border: #cfd6e2;
}
.chip--running {
  --chip-bg: #e7f0ff;
  --chip-fg: #1c5bb8;
  --chip-border: #b6cdf3;
}
.chip--waiting_input {
  --chip-bg: #fff5e0;
  --chip-fg: #8a5a00;
  --chip-border: #ecd39c;
}
.chip--accepted {
  --chip-bg: #e6f6ec;
  --chip-fg: #1c6b39;
  --chip-border: #b3dfc4;
}
.chip--failed {
  --chip-bg: #fdecec;
  --chip-fg: #a11d1d;
  --chip-border: #f0bcbc;
}
.chip--cancelled {
  --chip-bg: #f1f1f3;
  --chip-fg: #5c5f66;
  --chip-border: #d3d5da;
}
.chip--resumable {
  --chip-bg: #f0ecff;
  --chip-fg: #4a2fa8;
  --chip-border: #cdc0f2;
}
.chip--unknown {
  --chip-bg: #f4f1e6;
  --chip-fg: #6b5a1f;
  --chip-border: #ddd2b0;
}
</style>
