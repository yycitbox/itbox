<script setup lang="ts">
// How far the copy of a mailbox's older mail is. Reading and sending work
// while it runs.
import { computed } from 'vue'
import { formatNumber, t } from '../i18n'

export interface CopyState { done: number; total: number; left_seconds: number; paused: boolean }

const props = defineProps<{ copy: CopyState }>()
// Never 100% while there is still something to do.
const percent = computed(() => Math.floor((props.copy.done / props.copy.total) * 100))
const left = computed(() => {
  const s = props.copy.left_seconds
  if (!s || props.copy.paused) return ''
  let minutes = Math.max(1, Math.round(s / 60))
  if (minutes > 10) minutes = Math.round(minutes / 5) * 5 // a guess, not a promise
  return minutes < 90
    ? t('mail.copyMinutes', { n: formatNumber(minutes) })
    : t('mail.copyHours', { n: formatNumber(Math.round(minutes / 60)) })
})
</script>

<template>
  <div class="mail-copy card" role="status">
    <p>{{ t('mail.copying', { done: formatNumber(copy.done), total: formatNumber(copy.total) }) }}</p>
    <progress :value="copy.done" :max="copy.total" :aria-label="t('mail.copying', { done: formatNumber(copy.done), total: formatNumber(copy.total) })"></progress>
    <small>{{ formatNumber(percent) }}% <template v-if="left">· {{ left }}</template></small>
    <small>{{ t(copy.paused ? 'mail.copyPaused' : 'mail.copyMeanwhile') }}</small>
  </div>
</template>

<style scoped>
.mail-copy { display: grid; gap: .25rem; padding: .6rem .9rem; margin-block: .5rem; }
.mail-copy p { margin: 0; }
.mail-copy progress { width: 100%; height: .6rem; }
</style>
