<script setup lang="ts">
import { t } from '../i18n'
import { active, jobProblem, jobTime, type Job } from '../jobs'

defineProps<{ jobs: Job[] }>()
const emit = defineEmits<{ open: [chat: number]; stop: [id: number]; remove: [id: number]; close: [] }>()
</script>

<template>
  <div class="job-list">
    <p class="head">
      <strong>{{ t('jobs.mine') }}</strong>
      <button type="button" class="secondary" @click="emit('close')">{{ t('jobs.back') }}</button>
    </p>
    <p v-if="!jobs.length" class="note">{{ t('jobs.none') }}</p>
    <ul>
      <li v-for="j in jobs" :key="j.id" class="job-row">
        <button type="button" class="task" dir="auto" @click="emit('open', j.chat)">{{ j.task }}</button>
        <p class="note">
          {{ t(`jobs.state.${j.state}`) }}
          <template v-if="active(j)"> · {{ jobTime(j.next_run) }}</template>
          <template v-if="j.daily"> · {{ t('jobs.everyDay') }}</template>
          <template v-if="j.last_run"> · {{ t('jobs.last', { when: jobTime(j.last_run) }) }}</template>
        </p>
        <p v-if="j.error" class="error-message">{{ jobProblem(j.error) }}</p>
        <p class="actions">
          <button v-if="active(j)" type="button" class="secondary" @click="emit('stop', j.id)">{{ t('jobs.stop') }}</button>
          <button type="button" class="secondary" @click="emit('remove', j.id)">{{ t('chats.delete') }}</button>
        </p>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.head,
.actions {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem;
  margin: 0.25rem 0;
}
.actions {
  justify-content: flex-start;
}
ul {
  list-style: none;
  margin: 0;
  padding: 0;
}
.job-row {
  border-block-end: 1px solid var(--border);
  padding: 0.6rem 0;
}
.job-row p {
  margin: 0.2rem 0;
}
.task {
  background: transparent;
  border: 0;
  box-shadow: none;
  color: var(--text);
  padding: 0;
  font-weight: 600;
  text-align: start;
}
</style>
