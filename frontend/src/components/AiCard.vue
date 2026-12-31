<script setup lang="ts">
// The graphics card the assistant may run on. Only the platform can see the
// card and switch the engine onto it; an older one has nothing to show here.
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api, errorText } from '../api/client'
import { t } from '../i18n'

interface Card { supported: boolean; on: boolean; state: 'none' | 'no_toolkit' | 'ready'; name?: string; memory_gb?: number; active: boolean; changing: boolean }

const path = '/modules/ai-assistant/gpu'
const emit = defineEmits<{ changed: [] }>()
const card = ref<Card | null>(null)
const busy = ref(false)
const problem = ref('')

let timer: ReturnType<typeof setTimeout> | undefined
let gone = false

async function load() {
  clearTimeout(timer)
  const before = card.value
  try {
    card.value = await api.get<Card>(path)
    if (before?.changing && !card.value.changing) emit('changed')
  } catch {
    // Things restart while being set up; keep what was last known.
    if (!before?.changing) card.value = null
  }
  if (!gone && card.value?.changing) timer = setTimeout(load, 3000)
}
onMounted(load)
onBeforeUnmount(() => {
  gone = true
  clearTimeout(timer)
})

async function set(on: boolean) {
  busy.value = true
  problem.value = ''
  try {
    await api.put(path, { on })
    await load()
    // Otherwise the models are reloaded when the setting up ends.
    if (!card.value?.changing) emit('changed')
  } catch (e) {
    problem.value = errorText(e, t('ai.card.failed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section v-if="card?.supported" class="card">
    <h2>{{ t('ai.card.title') }}</h2>
    <p v-if="card.state === 'ready'">{{ t('ai.card.found', { name: card.name ?? '', memory: card.memory_gb ?? 0 }) }}</p>
    <p v-else>{{ t(`ai.card.${card.state}`) }}</p>
    <p v-if="card.changing" role="status">{{ t('ai.card.changing') }}</p>
    <template v-else-if="card.on && (card.state !== 'ready' || !card.active)">
      <p class="error-message">{{ t('ai.card.onProcessor') }}</p>
      <p v-if="card.state === 'ready'" class="hint">{{ t('ai.card.startFailed') }}</p>
    </template>
    <p v-if="!card.on && card.state === 'ready'" class="hint">{{ t('ai.card.download') }}</p>
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <p v-if="!card.changing" class="actions">
      <button v-if="card.on" type="button" class="secondary" :disabled="busy" @click="set(false)">{{ t('ai.card.stop') }}</button>
      <button v-if="card.state === 'ready' && !(card.on && card.active)" type="button" :disabled="busy" @click="set(true)">{{ card.on ? t('ai.card.retry') : t('ai.card.use') }}</button>
    </p>
  </section>
</template>

<style scoped>
.card {
  margin-bottom: 1rem;
  padding: 1rem 1.25rem;
}
.card h2 {
  margin-top: 0;
}
.actions {
  display: flex;
  gap: 0.75rem;
}
.hint {
  color: var(--text-dim);
}
</style>
