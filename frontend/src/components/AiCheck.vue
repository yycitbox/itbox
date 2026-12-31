<script setup lang="ts">
// The admin asks why something doesn't work. The server reads and changes
// nothing; every answer shows what was looked at. With a model that is big
// enough it looks further, and each step is shown as it happens.
import { computed, onBeforeUnmount, ref } from 'vue'
import { api, ApiError } from '../api/client'
import { formatDateTime, i18n, t } from '../i18n'

const props = defineProps<{ think?: boolean }>()

interface Finding { status: 'ok' | 'problem' | 'unknown' | 'info'; code: string; params?: Record<string, string>; fix?: string }
interface Diagnosis { outcome: string; answer: string; findings: Finding[]; choices?: string[]; person?: string; feature?: string }
interface Fact extends Finding { n: number; tool: string }
type Event =
  | { type: 'waiting' | 'tick' | 'done' | 'no_facts' }
  | { type: 'quick'; findings?: Finding[] }
  | { type: 'step'; tool: string }
  | { type: 'facts'; facts: Fact[] }
  | { type: 'ask'; text: string }
  | { type: 'opinion'; text: string; unchecked?: boolean }
  | { type: 'error'; code: 'model' | 'timeout' }
  | { type: 'refused'; code: string }
interface Looked {
  quick: Finding[]
  facts: Fact[]
  steps: string[]
  waiting?: boolean
  stopped?: boolean
  ask?: string
  opinion?: string
  unchecked?: boolean
  note?: string
}

const marks = { ok: '✓', problem: '✗', unknown: '?', info: '•' }
const question = ref('')
const previous = ref('')
const result = ref<Diagnosis | null>(null)
const busy = ref(false)
const problem = ref('')

// Typed plainly: vue-i18n's own type is too deep for the checker here.
const known = i18n.global.te as (key: string) => boolean

// The server sends codes for these words, so each language can say them. A
// fact from a check and one from a tool are worded apart.
function text(f: Finding, from: 'aiCheck' | 'aiThink' = 'aiCheck'): string {
  const params = { ...f.params }
  for (const key of ['status', 'schedule', 'destination', 'part', 'names']) {
    const word = `${from}.value.${params[key]?.replace(/ /g, '_')}`
    if (params[key] && known(word)) params[key] = t(word)
  }
  for (const key of ['at', 'when', 'since', 'until']) {
    if (params[key] && !Number.isNaN(Date.parse(params[key]))) params[key] = formatDateTime(params[key])
  }
  return t(`${from}.find.${f.code}`, params)
}

const looked = ref<Looked | null>(null)
const history: { question: string; answer: string }[] = []
let stopper: AbortController | undefined
onBeforeUnmount(() => stopper?.abort())

// Everything found, numbered as the opinion cites it.
const found = computed(() => [
  ...(looked.value?.quick ?? []).map((f) => ({ ...f, words: text(f) })),
  ...(looked.value?.facts ?? []).map((f) => ({ ...f, words: text(f, 'aiThink') })),
])

function take(e: Event, now: Looked, asked: string): boolean {
  if (e.type !== 'waiting' && e.type !== 'tick') now.waiting = false
  switch (e.type) {
    case 'waiting': now.waiting = true; break
    case 'quick': now.quick = e.findings ?? []; break
    case 'step': now.steps.push(e.tool); break
    case 'facts': now.facts.push(...e.facts); break
    case 'ask': now.ask = e.text; history.push({ question: asked, answer: e.text }); break
    case 'opinion':
      now.opinion = e.text
      now.unchecked = e.unchecked
      history.push({ question: asked, answer: e.text })
      break
    case 'no_facts': now.note = 'aiThink.noFacts'; break
    case 'error': now.note = e.code === 'timeout' ? 'aiThink.errorTimeout' : 'aiThink.errorModel'; break
    case 'refused': now.note = 'aiCheck.change'; break
  }
  return e.type === 'done'
}

async function lookInto(asked: string) {
  looked.value = { quick: [], facts: [], steps: [] }
  const now = looked.value
  let done = false
  stopper = new AbortController()
  try {
    await api.stream<Event>('/ai/think', { question: asked, history: history.slice(-6) }, (e) => {
      done = take(e, now, asked) || done
    }, stopper.signal)
    if (!done) throw new Error('cut off')
    question.value = ''
  } catch (e) {
    if (stopper.signal.aborted) now.stopped = true
    else throw e
  }
}

async function ask() {
  const asked = question.value.trim()
  if (!asked || busy.value) return
  busy.value = true
  problem.value = ''
  result.value = null
  looked.value = null
  try {
    if (props.think) return await lookInto(asked)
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
    <p v-if="!think" class="hint">{{ t('aiThink.needsBigger') }}</p>
    <form @submit.prevent="ask">
      <textarea v-model="question" rows="2" maxlength="1000" dir="auto" :aria-label="t('aiCheck.question')" :placeholder="t('aiCheck.example')" @keydown.enter.exact.prevent="ask"></textarea>
      <button type="submit" :disabled="busy || !question.trim()">{{ t('aiCheck.ask') }}</button>
    </form>
    <p v-if="busy && !think" role="status">{{ t('aiCheck.working') }}</p>
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <div v-if="looked" aria-live="polite">
      <template v-if="busy">
        <p role="status">{{ looked.waiting ? t('aiThink.waiting') : t('aiThink.looking') }}</p>
        <p class="steps">
          <span v-for="(tool, i) in looked.steps" :key="i">{{ t(`aiThink.tool.${tool}`) }}</span>
          <button type="button" class="secondary" @click="stopper?.abort()">{{ t('aiThink.stop') }}</button>
        </p>
      </template>
      <p v-if="looked.stopped">{{ t('aiThink.stopped') }}</p>
      <p v-if="looked.note">{{ t(looked.note) }}</p>
      <p v-if="looked.ask" class="answer" dir="auto">{{ looked.ask }}</p>
      <template v-if="looked.opinion">
        <h3>{{ t('aiThink.opinion') }}</h3>
        <p class="answer" dir="auto">{{ looked.opinion }}</p>
        <p v-if="looked.unchecked" class="error-message">{{ t('aiThink.unchecked') }}</p>
      </template>
      <template v-if="found.length">
        <h3>{{ t('aiCheck.checked') }}</h3>
        <ol>
          <li v-for="(f, i) in found" :key="i" :class="f.status">
            <span class="number">[{{ i + 1 }}]</span>
            <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
            <span dir="auto">{{ f.words }} <em v-if="f.fix">{{ t(`aiCheck.fix.${f.fix}`) }}</em></span>
          </li>
        </ol>
      </template>
    </div>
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
.steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem;
  align-items: center;
}
.steps span::before {
  content: '✓ ';
}
.number {
  color: var(--text-dim);
}
.problem > .number + span {
  color: var(--danger, #c0392b);
}
ul,
ol {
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
