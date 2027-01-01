<script setup lang="ts">
// What the assistant is about to do later. Nothing is scheduled until Confirm.
import { computed, ref } from 'vue'
import { t } from '../i18n'
import type { JobOffer } from '../jobs'

const props = defineProps<{ offer: JobOffer; able: boolean; problem?: string; typed?: boolean }>()
const emit = defineEmits<{ confirm: [job: JobOffer]; cancel: []; now: [] }>()

const two = (n: number) => String(n).padStart(2, '0')
const given = props.offer.run_at ? new Date(props.offer.run_at) : null
const task = ref(props.offer.task)
const date = ref(given ? `${given.getFullYear()}-${two(given.getMonth() + 1)}-${two(given.getDate())}` : '')
const time = ref(given ? `${two(given.getHours())}:${two(given.getMinutes())}` : '')
const daily = ref(props.offer.daily)
const complete = computed(() => !!(task.value.trim() && date.value && time.value))

function confirm() {
  if (!complete.value) return
  emit('confirm', { task: task.value.trim(), run_at: new Date(`${date.value}T${time.value}`).toISOString(), daily: daily.value })
}
</script>

<template>
  <div class="job-card">
    <form @submit.prevent="confirm">
      <p class="note">{{ t('jobs.new') }}</p>
      <template v-if="able">
        <textarea v-model="task" rows="2" maxlength="1000" dir="auto" :aria-label="t('jobs.task')"></textarea>
        <p class="when">
          <label>{{ t('jobs.date') }} <input v-model="date" type="date" /></label>
          <label>{{ t('jobs.time') }} <input v-model="time" type="time" /></label>
          <label class="daily"><input v-model="daily" type="checkbox" /> {{ t('jobs.daily') }}</label>
        </p>
      </template>
      <p v-else>{{ t('jobs.problem.too_small') }}</p>
      <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
      <p class="actions">
        <button v-if="able" type="submit" :disabled="!complete">{{ t('jobs.confirm') }}</button>
        <button type="button" class="secondary" @click="emit('cancel')">{{ t('chats.cancel') }}</button>
        <button v-if="!typed" type="button" class="secondary" @click="emit('now')">{{ t('jobs.now') }}</button>
      </p>
    </form>
  </div>
</template>

<style scoped>
.job-card form,
.when,
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin: 0;
}
.job-card form {
  flex-direction: column;
}
.job-card textarea {
  width: 100%;
  resize: vertical;
}
.when {
  align-items: center;
}
.daily {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
}
</style>
