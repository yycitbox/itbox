<script setup lang="ts">
// The admin asks why something doesn't work. The server runs fixed checks and
// changes nothing; every answer shows what was looked at.
import { ref } from 'vue'
import { api, ApiError } from '../api/client'
import { formatDateTime, t } from '../i18n'

interface Finding { status: 'ok' | 'problem' | 'unknown' | 'info'; code: string; params?: Record<string, string>; fix?: string }
interface Diagnosis { outcome: string; answer: string; findings: Finding[]; choices?: string[]; person?: string; feature?: string }

const marks = { ok: '✓', problem: '✗', unknown: '?', info: '•' }
const question = ref('')
const previous = ref('')
const result = ref<Diagnosis | null>(null)
const busy = ref(false)
const problem = ref('')

// The server sends codes for these words, so each language can say them.
function text(f: Finding): string {
  const params = { ...f.params }
  for (const key of ['status', 'schedule', 'destination']) if (params[key]) params[key] = t(`aiCheck.value.${params[key]}`)
  for (const key of ['at', 'when']) if (params[key]) params[key] = formatDateTime(params[key])
  return t(`aiCheck.find.${f.code}`, params)
}

async function ask() {
  const asked = question.value.trim()
  if (!asked || busy.value) return
  busy.value = true
  problem.value = ''
  result.value = null
  try {
    result.value = await api.post<Diagnosis>('/ai/check', { question: asked, previous: previous.value })
    previous.value = asked
    question.value = ''
  } catch (e) {
    problem.value = t(e instanceof ApiError && e.status === 429 ? 'aiCheck.busy' : 'aiCheck.failed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="card">
    <h2>{{ t('aiCheck.title') }}</h2>
    <p class="hint">{{ t('aiCheck.intro') }}</p>
    <form @submit.prevent="ask">
      <textarea v-model="question" rows="2" maxlength="1000" dir="auto" :aria-label="t('aiCheck.question')" :placeholder="t('aiCheck.example')" @keydown.enter.exact.prevent="ask"></textarea>
      <button type="submit" :disabled="busy || !question.trim()">{{ t('aiCheck.ask') }}</button>
    </form>
    <p v-if="busy" role="status">{{ t('aiCheck.working') }}</p>
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <div v-if="result" aria-live="polite">
      <p v-if="result.outcome !== 'checked'">{{ t(`aiCheck.${result.outcome}`, { names: result.choices?.join(', ') ?? '' }) }}</p>
      <template v-else>
        <p v-if="result.person || result.feature" class="hint">{{ t('aiCheck.about', { what: [result.person, result.feature].filter(Boolean).join(', ') }) }}</p>
        <p v-if="result.answer" class="answer" dir="auto">{{ result.answer }}</p>
        <h3>{{ t('aiCheck.checked') }}</h3>
        <ul>
          <li v-for="(f, i) in result.findings" :key="i" :class="f.status">
            <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
            <span dir="auto">{{ text(f) }} <em v-if="f.fix">{{ t(`aiCheck.fix.${f.fix}`) }}</em></span>
          </li>
        </ul>
      </template>
    </div>
  </section>
</template>

<style scoped>
.card {
  margin-bottom: 1rem;
  padding: 1rem 1.25rem;
}
h2 {
  margin-top: 0;
}
form {
  display: flex;
  gap: 0.5rem;
  align-items: flex-end;
}
textarea {
  flex: 1;
}
.answer {
  white-space: pre-wrap;
  line-height: 1.55;
}
ul {
  list-style: none;
  padding: 0;
}
li {
  display: flex;
  gap: 0.6rem;
  padding: 0.25rem 0;
  overflow-wrap: anywhere;
}
.problem > span:first-child {
  color: var(--danger, #c0392b);
}
.hint {
  color: var(--text-dim);
}
</style>
