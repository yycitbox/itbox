<script setup lang="ts">
// Questions answered from the wiki pages this person may read.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, ApiError, errorText } from '../../api/client'
import { t } from '../../i18n'
import PlanCard, { type Plan } from '../../components/PlanCard.vue'
import { today } from '../../tasks'
import { factText, marks, type Fact } from '../../aiFacts'
import ContactCard, { type Offer } from '../../components/ContactCard.vue'

interface Source { path: string; title: string }
interface Passage { page?: number; text: string }
interface Turn { question: string; answer?: string; sources?: Source[]; passages?: Passage[]; partial?: boolean; problem?: string; contact?: Offer; plan?: Plan; request?: string; closed?: boolean; looked?: Looked }
interface Looked { steps: string[]; facts: Fact[]; waiting?: boolean; unchecked?: boolean; general?: boolean }
type Event =
  | { type: 'waiting' | 'tick' | 'done' | 'no_facts' }
  | { type: 'step'; tool: string }
  | { type: 'facts'; facts: Fact[] }
  | { type: 'ask'; text: string }
  | { type: 'opinion'; text: string; unchecked?: boolean; general?: boolean }
  | { type: 'error'; code: 'model' | 'timeout' }
  | { type: 'offer'; contact?: Offer; plan?: Plan; request: string }

// Opened from the Files page, the questions are about that one file.
const route = useRoute()
const file = computed(() => (typeof route?.query.file === 'string' ? route.query.file : ''))
const fileName = computed(() => file.value.split('/').pop() ?? '')

const turns = ref<Turn[]>([])
const question = ref('')
const busy = ref(false)
const ready = ref<boolean | null>(null)
const canAddContacts = ref(false)
const canPlan = ref(false)
// With a model big enough the assistant looks through what this person may
// see, and each step is shown.
const think = ref(false)
let stopper: AbortController | undefined
onBeforeUnmount(() => stopper?.abort())
const log = ref<HTMLElement | null>(null)

// Another file is another conversation.
watch(file, () => (turns.value = []))

onMounted(async () => {
  try {
    const status = await api.get<{ ready: boolean; think?: boolean; contacts?: boolean; calendar?: boolean; tasks?: boolean }>('/portal/ai/status')
    ready.value = status.ready
    think.value = !!status.think
    canAddContacts.value = !!status.contacts
    canPlan.value = !!(status.calendar || status.tasks)
  } catch {
    ready.value = false
  }
})

function why(e: unknown): string {
  if (e instanceof ApiError) {
    const code = errorText(e, '')
    if (code === 'not_ready') return t('assistant.notReady')
    if (code === 'no_wiki') return t('assistant.noWiki')
    const about = { no_file: 'noFile', file_kind: 'fileKind', file_big: 'fileBig', no_text: 'noText', unreadable: 'unreadable' }[code]
    if (about) return t(`assistant.${about}`)
    if (e.status === 429) return t('assistant.busy')
  }
  return t('assistant.failed')
}

async function scroll() {
  await nextTick()
  log.value?.lastElementChild?.scrollIntoView?.({ block: 'nearest' })
}

function take(e: Event, turn: Turn) {
  const looked = turn.looked!
  if (e.type !== 'waiting' && e.type !== 'tick') looked.waiting = false
  switch (e.type) {
    case 'waiting': looked.waiting = true; break
    case 'step': looked.steps.push(e.tool); break
    case 'facts': looked.facts.push(...e.facts); break
    case 'ask': turn.answer = e.text; break
    case 'opinion': turn.answer = e.text; looked.unchecked = e.unchecked; looked.general = e.general; break
    case 'no_facts': turn.problem = t('aiThink.noFacts'); break
    case 'error': turn.problem = t(e.code === 'timeout' ? 'aiThink.errorTimeout' : 'aiThink.errorModel'); break
    case 'offer':
      turn.contact = e.contact
      turn.plan = e.plan
      turn.request = e.request
  }
}

// waitingCard is a contact or event still waiting for Save, which the next
// message can add to.
const waitingCard = () => turns.value.slice(0, -1).reverse().find((x) => (x.contact || x.plan) && !x.closed && x.request)

async function lookThrough(text: string, turn: Turn) {
  turn.looked = { steps: [], facts: [] }
  const waiting = waitingCard()
  const history = turns.value
    .slice(0, -1)
    .filter((x) => x.answer || x.looked?.facts.length)
    .slice(-6)
    .map((x) => ({ question: x.question, answer: (x.answer ?? x.looked!.facts.map((f) => factText(f, 'aiThink')).join(' ')).slice(0, 500) }))
  let done = false
  stopper = new AbortController()
  const signal = stopper.signal
  try {
    await api.stream<Event>('/portal/ai/think', { question: text, today: today(), history, ...(waiting ? { pending: waiting.request } : {}) }, (e) => {
      if (e.type === 'done') done = true
      else take(e, turn)
    }, signal)
    if (!done) throw new Error('cut off')
  } catch (e) {
    if (!signal.aborted) throw e
    turn.problem = t('aiThink.stopped')
  }
  // The new card takes the place of the one it added to.
  if (waiting && turn.request?.startsWith(`${waiting.request}\n`)) waiting.closed = true
}

async function ask() {
  const text = question.value.trim()
  // Which assistant answers is not known until the server has said.
  if (!text || busy.value || (!file.value && ready.value === null)) return
  // The last two answers give a follow-up question its meaning.
  const history = turns.value
    .filter((x) => x.answer)
    .slice(-2)
    .map((x) => ({ question: x.question, answer: x.answer }))
  turns.value.push({ question: text })
  const turn = turns.value[turns.value.length - 1]
  question.value = ''
  busy.value = true
  scroll()
  try {
    if (!file.value && think.value) {
      await lookThrough(text, turn)
    } else if (file.value) {
      const res = await api.post<{ answer: string; passages: Passage[]; partial: boolean }>('/portal/ai/file-ask', { path: file.value, question: text, history })
      turn.answer = res.answer
      turn.passages = res.passages
      turn.partial = res.partial
    } else {
      // A contact still waiting for Save can be added to.
      const waiting = turns.value.slice(0, -1).reverse().find((x) => (x.contact || x.plan) && !x.closed && x.request)
      const res = await api.post<{ answer: string; sources: Source[]; contact?: Offer; plan?: Plan; request?: string }>('/portal/ai/ask', {
        question: text,
        today: today(),
        history,
        ...(waiting ? { pending: waiting.request } : {}),
      })
      if (res.contact || res.plan) {
        // The new card takes the place of the one it added to.
        if (waiting && res.request?.startsWith(`${waiting.request}\n`)) waiting.closed = true
        turn.contact = res.contact
        turn.plan = res.plan
        turn.request = res.request
      } else {
        turn.answer = res.answer
        turn.sources = res.sources
        if (!res.answer) turn.problem = t('assistant.nothingFound')
      }
    }
  } catch (e) {
    turn.problem = why(e)
    question.value ||= text
  } finally {
    busy.value = false
    scroll()
  }
}

// A whole page is for the model; the reader gets its start and the link.
function short(f: Fact): string {
  const text = f.params?.text
  return factText(text && text.length > 300 ? { ...f, params: { ...f.params, text: `${text.slice(0, 300)}…` } } : f, 'aiThink')
}
// A page is linked when the answer says it used it, as in "[2]" or "[1, 2]".
function pagesUsed(x: Turn) {
  const cited = new Set([...(x.answer ?? '').matchAll(/\[([\d, ]+)\]/g)].flatMap((m) => m[1].split(',').map(Number)))
  const pages = x.looked!.facts.filter((f) => f.code === 'wiki_page' && f.params?.path && cited.has(f.n))
  return [...new Map(pages.map((f) => [f.params!.path, { path: f.params!.path, title: f.params!.title }])).values()]
}

const wikiPage = (path: string) => ({ name: 'portal-wiki', params: { pathMatch: path.split('/') } })
</script>

<template>
  <div>
    <h1>{{ t('assistant.title') }}</h1>
    <p v-if="file" class="about">
      {{ t('assistant.aboutFile') }} <strong><bdi>{{ fileName }}</bdi></strong>
      <router-link :to="{ name: 'portal-assistant' }">{{ t('assistant.askWiki') }}</router-link>
    </p>
    <p class="hint">{{ file ? t('assistant.fileIntro') : t(think ? 'assistant.introThink' : 'assistant.intro') }}</p>
    <p v-if="canAddContacts && !file" class="hint">{{ t('assistant.contactHint') }}</p>
    <p v-if="canPlan && !file" class="hint">{{ t('assistant.planHint') }}</p>
    <p v-if="ready === false" role="status">{{ t('assistant.notReady') }}</p>

    <div ref="log" class="log" aria-live="polite">
      <div v-for="(x, i) in turns" :key="i" class="turn">
        <p class="bubble mine" dir="auto">{{ x.question }}</p>
        <ContactCard v-if="x.contact && !x.closed" :offer="x.contact" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
        <PlanCard v-else-if="x.plan && !x.closed" :offer="x.plan" :request="x.request ?? x.question" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
        <div v-else-if="x.answer || x.problem || x.looked?.facts.length || (busy && i === turns.length - 1)" class="bubble theirs">
          <p v-if="x.answer" class="answer" dir="auto">{{ x.answer }}</p>
          <p v-if="x.problem">{{ x.problem }}</p>
          <template v-if="busy && i === turns.length - 1">
            <p role="status">{{ x.looked?.waiting ? t('aiThink.waiting') : x.looked ? t('aiThink.looking') : file ? t('assistant.readingFile') : t('assistant.working') }}</p>
            <p v-if="x.looked" class="steps">
              <span v-for="(tool, n) in x.looked.steps" :key="n">{{ t(`aiThink.tool.${tool}`) }}</span>
              <button type="button" class="secondary stop" @click="stopper?.abort()">{{ t('aiThink.stop') }}</button>
            </p>
          </template>
          <p v-if="x.looked?.unchecked" class="error-message">{{ t('aiThink.unchecked') }}</p>
          <p v-if="x.looked?.general" class="note">{{ t('aiThink.general') }}</p>
          <details v-if="x.looked?.facts.length" class="passages">
            <summary>{{ t('aiCheck.checked') }}</summary>
            <ol class="facts">
              <li v-for="f in x.looked.facts" :key="f.n" :class="f.status">
                <span class="number">[{{ f.n }}]</span>
                <span role="img" :aria-label="t(`aiCheck.status.${f.status}`)">{{ marks[f.status] }}</span>
                <span>{{ short(f) }}</span>
              </li>
            </ol>
          </details>
          <details v-if="x.passages?.length" class="passages">
            <summary>{{ t('assistant.fromFile') }}</summary>
            <p v-if="x.partial" class="note">{{ t('assistant.partial') }}</p>
            <blockquote v-for="(p, n) in x.passages" :key="n" dir="auto">
              <span v-if="p.page" class="note">{{ t('assistant.page', { page: p.page }) }}</span>
              {{ p.text }}
            </blockquote>
          </details>
          <p v-if="x.looked && pagesUsed(x).length" class="sources">
            {{ t('assistant.sources') }}
            <router-link v-for="s in pagesUsed(x)" :key="s.path" :to="wikiPage(s.path)"><bdi>{{ s.title }}</bdi></router-link>
          </p>
          <p v-if="x.sources?.length" class="sources">
            {{ t('assistant.sources') }}
            <router-link v-for="s in x.sources" :key="s.path" :to="wikiPage(s.path)"><bdi>{{ s.title }}</bdi></router-link>
          </p>
        </div>
      </div>
    </div>

    <form class="ask" @submit.prevent="ask">
      <textarea
        v-model="question"
        rows="2"
        maxlength="1000"
        dir="auto"
        :aria-label="t('assistant.question')"
        :placeholder="t('assistant.question')"
        @keydown.enter.exact.prevent="ask"
      ></textarea>
      <button type="submit" :disabled="busy || !question.trim() || ready === false || (!file && ready === null)">{{ t('assistant.ask') }}</button>
    </form>
  </div>
</template>

<style scoped>
.log {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  max-width: 48rem;
}
.turn {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.bubble {
  margin: 0;
  padding: 0.6rem 0.9rem;
  border-radius: 12px;
  border: 1px solid var(--border);
  max-width: 85%;
}
.bubble p {
  margin: 0;
}
.mine {
  align-self: flex-end;
  white-space: pre-wrap;
}
.theirs {
  align-self: flex-start;
}
.answer {
  white-space: pre-wrap;
  line-height: 1.55;
}
.bubble .sources {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.75rem;
  margin-top: 0.5rem;
  font-size: 0.9rem;
  color: var(--text-dim);
}
.passages {
  margin-top: 0.5rem;
  font-size: 0.9rem;
}
.passages blockquote {
  margin: 0.5rem 0 0;
  padding-inline-start: 0.75rem;
  border-inline-start: 3px solid var(--border);
}
.passages .note {
  display: block;
  color: var(--text-dim);
}
.about {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.75rem;
}
.ask {
  display: flex;
  gap: 0.5rem;
  align-items: flex-end;
  max-width: 48rem;
  margin-top: 1rem;
}
.ask textarea {
  flex: 1;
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
.facts {
  list-style: none;
  padding: 0;
}
.facts li {
  display: flex;
  gap: 0.6rem;
  padding: 0.2rem 0;
  overflow-wrap: anywhere;
}
.number {
  color: var(--text-dim);
  flex-shrink: 0;
  white-space: nowrap;
}
.hint {
  color: var(--text-dim);
}
</style>
