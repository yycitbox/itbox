<script setup lang="ts">
// The admin asks why something doesn't work. The server reads and changes
// nothing; every answer shows what was looked at. With a model that is big
// enough it looks further, and each step is shown as it happens.
import { onBeforeUnmount, ref } from 'vue'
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

// One question and what came of it: a look, or a single check.
interface Turn { question: string; looked?: Looked; result?: Diagnosis; problem?: string }

const marks = { ok: '✓', problem: '✗', unknown: '?', info: '•' }
const question = ref('')
const previous = ref('')
const turns = ref<Turn[]>([])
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

// What the model is told was said. It lives here, and goes with the page.
let history: { question: string; answer: string }[] = []
let stopper: AbortController | undefined
onBeforeUnmount(() => stopper?.abort())

// Everything found, numbered as the opinion cites it.
const found = (looked: Looked) => [
  ...looked.quick.map((f) => ({ ...f, words: text(f) })),
  ...looked.facts.map((f) => ({ ...f, words: text(f, 'aiThink') })),
]

function take(e: Event, now: Looked): boolean {
  if (e.type !== 'waiting' && e.type !== 'tick') now.waiting = false
  switch (e.type) {
    case 'waiting': now.waiting = true; break
    case 'quick': now.quick = e.findings ?? []; break
    case 'step': now.steps.push(e.tool); break
    case 'facts': now.facts.push(...e.facts); break
    case 'ask': now.ask = e.text; break
    case 'opinion': now.opinion = e.text; now.unchecked = e.unchecked; break
    case 'no_facts': now.note = 'aiThink.noFacts'; break
    case 'error': now.note = e.code === 'timeout' ? 'aiThink.errorTimeout' : 'aiThink.errorModel'; break
    case 'refused': now.note = 'aiCheck.change'; break
  }
  return e.type === 'done'
}

async function lookInto(asked: string) {
  let turn: Turn | undefined
  let done = false
  stopper = new AbortController()
  const signal = stopper.signal
  // The exchange appears with its first event: a question that was refused
  // outright leaves nothing behind.
  const now = () => {
    if (!turn) {
      turns.value.push({ question: asked, looked: { quick: [], facts: [], steps: [] } })
      turn = turns.value[turns.value.length - 1]
    }
    return turn
  }
  try {
    await api.stream<Event>('/ai/think', { question: asked, history: history.slice(-6) }, (e) => {
      done = take(e, now().looked!) || done
    }, signal)
    if (!done) throw new Error('cut off')
    question.value = ''
  } catch (e) {
    if (signal.aborted) now().looked!.stopped = true
    else if (turn) turn.problem = t('aiCheck.failed')
    else throw e
  }
  // A follow-up needs its subject even when there was no opinion.
  const looked = turn?.looked
  if (!looked) return
  const said = looked.opinion ?? looked.ask ?? found(looked).map((f) => f.words).join(' ')
  if (said) history.push({ question: asked, answer: said.slice(0, 500) })
}

async function ask() {
  const asked = question.value.trim()
  if (!asked || busy.value) return
  busy.value = true
  problem.value = ''
  try {
    if (props.think) return await lookInto(asked)
    const result = await api.post<Diagnosis>('/ai/check', { question: asked, previous: previous.value })
    turns.value.push({ question: asked, result })
    previous.value = asked
    question.value = ''
  } catch (e) {
    problem.value = t(e instanceof ApiError && e.status === 429 ? 'aiCheck.busy' : 'aiCheck.failed')
  } finally {
    busy.value = false
  }
}

function startOver() {
  turns.value = []
  history = []
  previous.value = ''
  problem.value = ''
}
</script>

<template>
  <section class="card">
    <h2>{{ t('aiCheck.title') }}</h2>
    <p class="hint">{{ t('aiCheck.intro') }}</p>
    <p v-if="!think" class="hint">{{ t('aiThink.needsBigger') }}</p>
    <div aria-live="polite">
      <div v-for="(turn, i) in turns" :key="i" class="turn">
        <p class="asked" dir="auto"><strong>{{ t('aiThink.you') }}</strong> {{ turn.question }}</p>
        <template v-if="turn.looked">
          <template v-if="busy && i === turns.length - 1">
            <p role="status">{{ turn.looked.waiting ? t('aiThink.waiting') : t('aiThink.looking') }}</p>
            <p class="steps">
              <span v-for="(tool, n) in turn.looked.steps" :key="n">{{ t(`aiThink.tool.${tool}`) }}</span>
              <button type="button" class="secondary stop" @click="stopper?.abort()">{{ t('aiThink.stop') }}</button>
            </p>
          </template>
          <p v-if="turn.looked.stopped">{{ t('aiThink.stopped') }}</p>
          <p v-if="turn.looked.note">{{ t(turn.looked.note) }}</p>
          <p v-if="turn.looked.ask" class="answer" dir="auto">{{ turn.looked.ask }}</p>
          <template v-if="turn.looked.opinion">
            <h3>{{ t('aiThink.opinion') }}</h3>
            <p class="answer" dir="auto">{{ turn.looked.opinion }}</p>
            <p v-if="turn.looked.unchecked" class="error-message">{{ t('aiThink.unchecked') }}</p>
          </template>
          <component :is="i === turns.length - 1 ? 'div' : 'details'" v-if="found(turn.looked).length">
            <component :is="i === turns.length - 1 ? 'h3' : 'summary'">{{ t('aiCheck.checked') }}</component>
            <ol>
              <li v-for="(f, n) in found(turn.looked)" :key="n" :class="f.status">
                <span class="number">[{{ n + 1 }}]</span>
                <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
                <span dir="auto">{{ f.words }} <em v-if="f.fix">{{ t(`aiCheck.fix.${f.fix}`) }}</em></span>
              </li>
            </ol>
          </component>
        </template>
        <template v-else-if="turn.result">
          <p v-if="turn.result.outcome !== 'checked'">{{ t(`aiCheck.${turn.result.outcome}`, { names: turn.result.choices?.join(', ') ?? '' }) }}</p>
          <template v-else>
            <p v-if="turn.result.person || turn.result.feature" class="hint">{{ t('aiCheck.about', { what: [turn.result.person, turn.result.feature].filter(Boolean).join(', ') }) }}</p>
            <p v-if="turn.result.answer" class="answer" dir="auto">{{ turn.result.answer }}</p>
            <component :is="i === turns.length - 1 ? 'div' : 'details'">
              <component :is="i === turns.length - 1 ? 'h3' : 'summary'">{{ t('aiCheck.checked') }}</component>
              <ul>
                <li v-for="(f, n) in turn.result.findings" :key="n" :class="f.status">
                  <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
                  <span dir="auto">{{ text(f) }} <em v-if="f.fix">{{ t(`aiCheck.fix.${f.fix}`) }}</em></span>
                </li>
              </ul>
            </component>
          </template>
        </template>
        <p v-if="turn.problem" role="alert" class="error-message">{{ turn.problem }}</p>
      </div>
    </div>
    <p v-if="busy && !think" role="status">{{ t('aiCheck.working') }}</p>
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <form @submit.prevent="ask">
      <textarea v-model="question" rows="2" maxlength="1000" dir="auto" :aria-label="t('aiCheck.question')" :placeholder="t('aiCheck.example')" @keydown.enter.exact.prevent="ask"></textarea>
      <button type="submit" :disabled="busy || !question.trim()">{{ t('aiCheck.ask') }}</button>
    </form>
    <p v-if="turns.length">
      <button type="button" class="secondary fresh" :disabled="busy" @click="startOver">{{ t('aiThink.fresh') }}</button>
    </p>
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
.turn {
  border-bottom: 1px solid var(--border, #ddd);
  margin-bottom: 1rem;
}
summary {
  cursor: pointer;
}
.number {
  color: var(--text-dim);
  flex-shrink: 0;
  white-space: nowrap;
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
