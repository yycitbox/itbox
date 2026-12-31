<script setup lang="ts">
// The graphics card the assistant may run on. Only the platform can see the
// card and switch the engine onto it; an older one has nothing to show here.
import { onMounted, ref } from 'vue'
import { api, errorText } from '../api/client'
import { t } from '../i18n'

interface Card { supported: boolean; on: boolean; state: 'none' | 'no_toolkit' | 'ready'; name?: string; memory_gb?: number }

const path = '/modules/ai-assistant/gpu'
const emit = defineEmits<{ changed: [] }>()
const card = ref<Card | null>(null)
const busy = ref(false)
const problem = ref('')

async function load() {
  try {
    card.value = await api.get<Card>(path)
  } catch {
    card.value = null
  }
}
onMounted(load)

async function set(on: boolean) {
  busy.value = true
  problem.value = ''
  try {
    await api.put(path, { on })
    await load()
    emit('changed')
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
    <p v-if="card.on && card.state !== 'ready'" class="error-message">{{ t('ai.card.onProcessor') }}</p>
    <p v-if="!card.on && card.state === 'ready'" class="hint">{{ t('ai.card.download') }}</p>
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <button v-if="card.on" type="button" class="secondary" :disabled="busy" @click="set(false)">{{ t('ai.card.stop') }}</button>
    <button v-else-if="card.state === 'ready'" type="button" :disabled="busy" @click="set(true)">{{ t('ai.card.use') }}</button>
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
.hint {
  color: var(--text-dim);
}
</style>
