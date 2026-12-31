<script setup lang="ts">
// The admin asks why something doesn't work. The server reads and changes
// nothing; every answer shows what was looked at. With a model that is big
// enough it looks further, and each step is shown as it happens.
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api, ApiError, errorText } from '../api/client'
import ChatList from './ChatList.vue'
import AnswerText from './AnswerText.vue'
import { useChats, type SavedMessage } from '../chats'
import { t } from '../i18n'
import { factText as text, marks, type Fact, type Finding } from '../aiFacts'

const props = defineProps<{ think?: boolean }>()

interface Diagnosis { outcome: string; answer: string; findings: Finding[]; choices?: string[]; person?: string; feature?: string }
type Event =
  | { type: 'waiting' | 'tick' | 'done' | 'no_facts' | 'unsaved' }
  | { type: 'chat'; chat: number; title: string }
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
interface Turn { question: string; looked?: Looked; result?: Diagnosis; problem?: string; unsaved?: boolean }

const question = ref('')
const turns = ref<Turn[]>([])
const busy = ref(false)
const problem = ref('')
const chats = useChats('/ai/chats')
onMounted(chats.load)

let stopper: AbortController | undefined
let shown = 0
onBeforeUnmount(() => {
  shown++
  stopper?.abort()
})

// What is still coming belongs to the chat it was asked in.
function leave() {
  shown++
  stopper?.abort()
  busy.value = false
  problem.value = ''
}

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

// Which chat the next question belongs to.
const inChat = () => (chats.current ? { chat: chats.current } : {})

async function lookInto(asked: string) {
  const mine = shown
  let turn: Turn | undefined
  let done = false
  let unsaved = false
  stopper = new AbortController()
  const signal = stopper.signal
  // The exchange appears with its first event: a question that was refused
  // outright leaves nothing behind.
  const now = () => {
    if (!turn) {
      turns.value.push({ question: asked, looked: { quick: [], facts: [], steps: [] } })
      turn = turns.value[turns.value.length - 1]
    }
    turn.unsaved = unsaved
    return turn
  }
  try {
    await api.stream<Event>('/ai/think', { question: asked, ...inChat() }, (e) => {
      if (mine !== shown) return
      if (e.type === 'chat') chats.started(e.chat, e.title)
      else if (e.type === 'unsaved') {
        unsaved = true
        if (turn) turn.unsaved = true
      } else done = take(e, now().looked!) || done
    }, signal)
    if (!done) throw new Error('cut off')
    question.value = ''
  } catch (e) {
    if (mine !== shown) return
    if (signal.aborted) now().looked!.stopped = true
    else if (turn) turn.problem = t('aiCheck.failed')
    else throw e
  }
}

async function ask() {
  const asked = question.value.trim()
  if (!asked || busy.value) return
  const mine = shown
  busy.value = true
  problem.value = ''
  try {
    if (props.think) return await lookInto(asked)
    const result = await api.post<Diagnosis & { chat?: number; title?: string; unsaved?: boolean }>('/ai/check', { question: asked, ...inChat() })
    if (mine !== shown) return
    turns.value.push({ question: asked, result, unsaved: result.unsaved })
    if (result.chat) chats.started(result.chat, result.title ?? asked)
    question.value = ''
  } catch (e) {
    if (mine !== shown) return
    if (e instanceof ApiError && errorText(e, '') === 'no_chat') lost(chats.current)
    else problem.value = t(e instanceof ApiError && e.status === 429 ? 'aiCheck.busy' : 'aiCheck.failed')
  } finally {
    if (mine === shown) busy.value = false
  }
}

function fresh() {
  leave()
  chats.fresh()
  turns.value = []
}

function lost(id: number) {
  chats.forget(id)
  turns.value = []
  problem.value = t('chats.gone')
}

async function open(id: number) {
  if (id === chats.current && turns.value.length) return
  leave()
  const mine = shown
  chats.current = id
  turns.value = []
  try {
    const found = await chats.open(id)
    if (mine === shown) turns.value = found.messages.map(turnFrom)
  } catch (e) {
    if (mine !== shown) return
    if (e instanceof ApiError && errorText(e, '') === 'no_chat') lost(id)
    else problem.value = t('aiCheck.failed')
  }
}

async function remove(id: number) {
  const open = chats.current === id
  try {
    await chats.remove(id)
  } catch {
    problem.value = t('aiCheck.failed')
    return
  }
  if (open) fresh()
}
async function rename(id: number, title: string) {
  try {
    await chats.rename(id, title)
  } catch {
    problem.value = t('aiCheck.failed')
  }
}

const notes: Record<string, string> = { no_facts: 'aiThink.noFacts', timeout: 'aiThink.errorTimeout', model: 'aiThink.errorModel', change: 'aiCheck.change' }
function turnFrom(m: SavedMessage): Turn {
  const d = m.detail ?? {}
  if (d.check) return { question: m.question, result: d.check as Diagnosis }
  return {
    question: m.question,
    looked: {
      quick: d.quick ?? [],
      facts: d.facts ?? [],
      steps: [],
      opinion: m.answer || undefined,
      unchecked: d.unchecked,
      note: d.code ? notes[d.code] : undefined,
      stopped: m.state === 'stopped',
    },
    problem: m.state === 'working' ? t('chats.working') : m.state === 'error' && !d.code ? t('aiCheck.failed') : undefined,
  }
}
</script>

<template>
  <section class="card">
    <h2>{{ t('aiCheck.title') }}</h2>
    <p class="hint">{{ t('aiCheck.intro') }}</p>
    <p v-if="!think" class="hint">{{ t('aiThink.needsBigger') }}</p>
    <div class="with-list">
    <ChatList
      class="past"
      :chats="chats.list"
      :current="chats.current"
      :more="chats.more"
      @open="open"
      @new="fresh"
      @rename="rename"
      @remove="remove"
      @older="chats.older()"
    />
    <div class="talk">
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
          <AnswerText v-if="turn.looked.ask" :text="turn.looked.ask" />
          <template v-if="turn.looked.opinion">
            <h3>{{ t('aiThink.opinion') }}</h3>
            <AnswerText :text="turn.looked.opinion" />
            <p v-if="turn.looked.unchecked" class="error-message">{{ t('aiThink.unchecked') }}</p>
          </template>
          <component :is="i === turns.length - 1 ? 'div' : 'details'" v-if="found(turn.looked).length">
            <component :is="i === turns.length - 1 ? 'h3' : 'summary'">{{ t('aiCheck.checked') }}</component>
            <ol>
              <li v-for="(f, n) in found(turn.looked)" :key="n" :class="f.status">
                <span class="number">[{{ n + 1 }}]</span>
                <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
                <span>{{ f.words }} <em v-if="f.fix">{{ t(`aiCheck.fix.${f.fix}`) }}</em></span>
              </li>
            </ol>
          </component>
        </template>
        <template v-else-if="turn.result">
          <p v-if="turn.result.outcome !== 'checked'">{{ t(`aiCheck.${turn.result.outcome}`, { names: turn.result.choices?.join(', ') ?? '' }) }}</p>
          <template v-else>
            <p v-if="turn.result.person || turn.result.feature" class="hint">{{ t('aiCheck.about', { what: [turn.result.person, turn.result.feature].filter(Boolean).join(', ') }) }}</p>
            <AnswerText v-if="turn.result.answer" :text="turn.result.answer" />
            <component :is="i === turns.length - 1 ? 'div' : 'details'">
              <component :is="i === turns.length - 1 ? 'h3' : 'summary'">{{ t('aiCheck.checked') }}</component>
              <ul>
                <li v-for="(f, n) in turn.result.findings" :key="n" :class="f.status">
                  <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
                  <span>{{ text(f) }} <em v-if="f.fix">{{ t(`aiCheck.fix.${f.fix}`) }}</em></span>
                </li>
              </ul>
            </component>
          </template>
        </template>
        <p v-if="turn.problem" role="alert" class="error-message">{{ turn.problem }}</p>
        <p v-if="turn.unsaved" class="hint">{{ t('chats.unsaved') }}</p>
      </div>
    </div>
    <p v-if="busy && !think" role="status">{{ t('aiCheck.working') }}</p>
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <form @submit.prevent="ask">
      <textarea v-model="question" rows="2" maxlength="1000" dir="auto" :aria-label="t('aiCheck.question')" :placeholder="t('aiCheck.example')" @keydown.enter.exact.prevent="ask"></textarea>
      <button type="submit" :disabled="busy || !question.trim()">{{ t('aiCheck.ask') }}</button>
    </form>
    </div>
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
.with-list {
  display: grid;
  grid-template-columns: 14rem minmax(0, 1fr);
  gap: 1.25rem;
  align-items: start;
}
.past {
  max-height: 28rem;
}
@media (max-width: 800px) {
  .with-list {
    grid-template-columns: minmax(0, 1fr);
  }
  .past {
    max-height: 12rem;
  }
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
