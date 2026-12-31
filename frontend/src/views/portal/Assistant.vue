<script setup lang="ts">
// A chat with the assistant, and the list of the earlier ones.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, ApiError, errorText } from '../../api/client'
import { t } from '../../i18n'
import PlanCard, { type Plan } from '../../components/PlanCard.vue'
import { today } from '../../tasks'
import { factText, marks, type Fact } from '../../aiFacts'
import ContactCard, { type Offer } from '../../components/ContactCard.vue'
import ChatList from '../../components/ChatList.vue'
import AnswerText from '../../components/AnswerText.vue'
import { copyText, useChats, type SavedMessage } from '../../chats'
import { usePortalModulesStore } from '../../stores/portalModules'

interface Source { path: string; title: string }
interface Passage { page?: number; text: string }
interface Turn { question: string; answer?: string; sources?: Source[]; passages?: Passage[]; partial?: boolean; problem?: string; contact?: Offer; plan?: Plan; request?: string; closed?: boolean; looked?: Looked; unsaved?: boolean; card?: string }
interface Looked { steps: string[]; facts: Fact[]; waiting?: boolean; unchecked?: boolean; general?: boolean }
type Event =
  | { type: 'chat'; chat: number; title: string }
  | { type: 'unsaved' }
  | { type: 'waiting' | 'tick' | 'done' | 'no_facts' }
  | { type: 'step'; tool: string }
  | { type: 'facts'; facts: Fact[] }
  | { type: 'ask'; text: string }
  | { type: 'opinion'; text: string; unchecked?: boolean; general?: boolean }
  | { type: 'error'; code: 'model' | 'timeout' }
  | { type: 'offer'; contact?: Offer; plan?: Plan; request: string }

// Opened from the Files page, or in a chat begun there, the questions are
// about that one file.
const route = useRoute()
const router = useRouter()
const query = (name: string) => (typeof route?.query[name] === 'string' ? (route.query[name] as string) : '')
const chatFile = ref('')
const file = computed(() => chatFile.value || query('file'))
const fileName = computed(() => file.value.split('/').pop() ?? '')

const chats = useChats('/portal/ai/chats')
const portalModules = usePortalModulesStore()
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
let shown = 0
// An answer still coming when the page is left must not touch the next page.
onBeforeUnmount(() => {
  shown++
  stopper?.abort()
})
const log = ref<HTMLElement | null>(null)

// What is still coming belongs to the chat it was asked in: after another one
// is shown it is left where it is.
function leave() {
  shown++
  stopper?.abort()
  busy.value = false
  problem.value = ''
  listOpen.value = false
}

// The open chat is in the address, so a reload keeps it and Back goes to the
// one before. A new chat getting its number is the same place.
function address(chat: number, to: 'push' | 'replace' = 'replace') {
  if (query('chat') === (chat ? String(chat) : '') && (chat || !query('file'))) return
  router?.[to]({ query: chat ? { chat: String(chat) } : {} })
}

function leaveChat() {
  leave()
  chats.fresh()
  chatFile.value = ''
  turns.value = []
}

function fresh() {
  leaveChat()
  address(0, 'push')
}

async function openChat(id: number) {
  // Clicking the chat on screen must not cut off its answer.
  if (id === chats.current && turns.value.length) {
    listOpen.value = false
    return
  }
  leave()
  const mine = shown
  chats.current = id
  turns.value = []
  address(id, 'push')
  try {
    const found = await chats.open(id)
    if (mine !== shown) return
    chatFile.value = found.chat.file ?? ''
    turns.value = found.messages.map(turnFrom)
    scroll()
  } catch (e) {
    if (mine !== shown) return
    if (gone(e)) lost(id)
    else problem.value = t('assistant.failed')
  }
}

const gone = (e: unknown) => e instanceof ApiError && errorText(e, '') === 'no_chat'
function lost(id: number) {
  chats.forget(id)
  chatFile.value = ''
  turns.value = []
  problem.value = t('chats.gone')
  address(0)
}

async function remove(id: number) {
  const open = chats.current === id
  try {
    await chats.remove(id)
  } catch {
    problem.value = t('assistant.failed')
    return
  }
  if (open) fresh()
}
async function rename(id: number, title: string) {
  try {
    await chats.rename(id, title)
  } catch {
    problem.value = t('assistant.failed')
  }
}

function turnFrom(m: SavedMessage): Turn {
  const d = m.detail ?? {}
  const turn: Turn = { question: m.question, answer: m.answer || undefined, sources: d.sources, passages: d.passages, partial: d.partial, card: d.card }
  if (d.facts?.length || d.general || d.unchecked) turn.looked = { steps: [], facts: d.facts ?? [], unchecked: d.unchecked, general: d.general }
  if (m.state === 'working') turn.problem = t('chats.working')
  else if (m.state === 'stopped') turn.problem = t('aiThink.stopped')
  else if (d.code === 'no_facts') turn.problem = t('aiThink.noFacts')
  else if (d.code === 'nothing') turn.problem = t('assistant.nothingFound')
  else if (d.code === 'timeout') turn.problem = t('aiThink.errorTimeout')
  else if (d.code === 'model') turn.problem = t('aiThink.errorModel')
  else if (m.state === 'error') turn.problem = t('assistant.failed')
  return turn
}

// Another file is another conversation.
watch(() => query('file'), (now) => now && leaveChat())
// Back and forward move between chats.
watch(() => query('chat'), (now) => {
  const id = Number(now) || 0
  if (id === chats.current) return
  if (id) openChat(id)
  else fresh()
})

const examples = computed(() => {
  const m = portalModules.modules
  return [
    m.wiki && t('chats.examples.wiki'),
    portalModules.fileshareHostname && t('chats.examples.files'),
    portalModules.calendarAvailable && t('chats.examples.calendar'),
    m.tasks && t('chats.examples.tasks'),
    portalModules.contactsAvailable && t('chats.examples.contacts'),
  ].filter((x): x is string => !!x).slice(0, 3).concat(t('chats.examples.write'))
})
function askExample(text: string) {
  question.value = text
  ask()
}

const listOpen = ref(false)
const problem = ref('')
const copied = ref(-1)
async function copy(i: number, text: string) {
  if (await copyText(text)) copied.value = i
}

onMounted(async () => {
  chats.load()
  if (Number(query('chat'))) openChat(Number(query('chat')))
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
  if (log.value) log.value.scrollTop = log.value.scrollHeight
}

function take(e: Event, turn: Turn) {
  const looked = turn.looked!
  if (e.type !== 'waiting' && e.type !== 'tick') looked.waiting = false
  switch (e.type) {
    case 'chat':
      chats.started(e.chat, e.title)
      address(e.chat)
      break
    case 'unsaved': turn.unsaved = true; break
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

// Which chat the next question belongs to.
const inChat = () => (chats.current ? { chat: chats.current } : {})

async function lookThrough(text: string, turn: Turn) {
  turn.looked = { steps: [], facts: [] }
  const mine = shown
  const waiting = waitingCard()
  let done = false
  stopper = new AbortController()
  const signal = stopper.signal
  try {
    await api.stream<Event>('/portal/ai/think', { question: text, today: today(), ...inChat(), ...(waiting ? { pending: waiting.request } : {}) }, (e) => {
      if (mine !== shown) return
      if (e.type === 'done') done = true
      else {
        take(e, turn)
        scroll()
      }
    }, signal)
    if (!done) throw new Error('cut off')
  } catch (e) {
    if (!signal.aborted) throw e
    turn.problem = t('aiThink.stopped')
  }
  // The new card takes the place of the one it added to.
  if (waiting && turn.request?.startsWith(`${waiting.request}\n`)) waiting.closed = true
}

interface Reply { chat?: number; title?: string; unsaved?: boolean }
function place(res: Reply, turn: Turn) {
  turn.unsaved = res.unsaved
  if (!res.chat) return
  chats.started(res.chat, res.title ?? turn.question)
  address(res.chat)
}

async function ask() {
  const text = question.value.trim()
  // Which assistant answers is not known until the server has said.
  if (!text || busy.value || ready.value === false || (!file.value && ready.value === null)) return
  turns.value.push({ question: text })
  const turn = turns.value[turns.value.length - 1]
  const mine = shown
  question.value = ''
  problem.value = ''
  busy.value = true
  scroll()
  try {
    if (!file.value && think.value) {
      await lookThrough(text, turn)
    } else if (file.value) {
      const res = await api.post<Reply & { answer: string; passages: Passage[]; partial: boolean }>('/portal/ai/file-ask', { path: file.value, question: text, ...inChat() })
      if (mine !== shown) return
      chatFile.value = file.value
      turn.answer = res.answer
      turn.passages = res.passages
      turn.partial = res.partial
      place(res, turn)
    } else {
      // A contact still waiting for Save can be added to.
      const waiting = waitingCard()
      const res = await api.post<Reply & { answer: string; sources: Source[]; contact?: Offer; plan?: Plan; request?: string }>('/portal/ai/ask', {
        question: text,
        today: today(),
        ...inChat(),
        ...(waiting ? { pending: waiting.request } : {}),
      })
      if (mine !== shown) return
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
      place(res, turn)
    }
  } catch (e) {
    if (mine !== shown) return
    if (gone(e)) lost(chats.current)
    else turn.problem = why(e)
    question.value ||= text
  } finally {
    if (mine === shown) {
      busy.value = false
      scroll()
    }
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
  <div class="assistant">
    <button type="button" class="secondary toggle" :aria-expanded="listOpen" @click="listOpen = !listOpen">{{ t('chats.title') }}</button>
    <ChatList
      class="side-list"
      :class="{ shown: listOpen }"
      :chats="chats.list"
      :current="chats.current"
      :more="chats.more"
      @open="openChat"
      @new="fresh"
      @rename="rename"
      @remove="remove"
      @older="chats.older()"
    />
    <section class="talk">
      <h1>{{ t('assistant.title') }}</h1>
      <p v-if="file" class="about">
        {{ t('assistant.aboutFile') }} <strong><bdi>{{ fileName }}</bdi></strong>
        <button type="button" class="secondary" @click="fresh">{{ t('assistant.askWiki') }}</button>
      </p>
      <p v-if="ready === false" role="status">{{ t('assistant.notReady') }}</p>
      <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>

      <div ref="log" class="log" aria-live="polite">
        <div v-if="!turns.length" class="empty">
          <p class="hint">{{ file ? t('assistant.fileIntro') : t(think ? 'assistant.introThink' : 'assistant.intro') }}</p>
          <div v-if="!file && ready" class="examples">
            <button v-for="x in examples" :key="x" type="button" class="secondary example" @click="askExample(x)">{{ x }}</button>
          </div>
        </div>
        <div v-for="(x, i) in turns" :key="i" class="turn">
          <p class="bubble mine" dir="auto">{{ x.question }}</p>
          <ContactCard v-if="x.contact && !x.closed" :offer="x.contact" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
          <PlanCard v-else-if="x.plan && !x.closed" :offer="x.plan" :request="x.request ?? x.question" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
          <div v-else-if="x.answer || x.problem || x.card || x.looked?.facts.length || (busy && i === turns.length - 1)" class="theirs">
            <AnswerText v-if="x.answer" :text="x.answer" />
            <p v-if="x.card" class="note">{{ t(`chats.card.${x.card}`) }}</p>
            <p v-if="x.problem">{{ x.problem }}</p>
            <template v-if="busy && i === turns.length - 1">
              <p role="status">{{ x.looked?.waiting ? t('aiThink.waiting') : x.looked ? t('aiThink.looking') : file ? t('assistant.readingFile') : t('assistant.working') }}</p>
              <p v-if="x.looked" class="steps">
                <span v-for="(tool, n) in x.looked.steps" :key="n">{{ t(`aiThink.tool.${tool}`) }}</span>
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
            <p v-if="x.unsaved" class="note">{{ t('chats.unsaved') }}</p>
            <button v-if="x.answer" type="button" class="secondary copy" @click="copy(i, x.answer)">{{ copied === i ? t('chats.copied') : t('chats.copy') }}</button>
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
        <button v-if="busy && think && !file" type="button" class="secondary stop" @click="stopper?.abort()">{{ t('aiThink.stop') }}</button>
        <button v-else type="submit" :disabled="busy || !question.trim() || ready === false || (!file && ready === null)">{{ t('assistant.ask') }}</button>
      </form>
    </section>
  </div>
</template>

<style scoped>
.assistant {
  display: grid;
  grid-template-columns: 15rem minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  gap: 1.5rem;
  height: calc(100vh - 4.5rem);
  height: calc(100dvh - 4.5rem);
}
.talk {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  max-width: 52rem;
}
.toggle {
  display: none;
}
.log {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
  padding-block: 0.5rem;
}
.turn {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
}
.bubble {
  margin: 0;
  padding: 0.6rem 0.9rem;
  border-radius: 14px;
  border: 1px solid var(--border);
  max-width: 85%;
}
.mine {
  align-self: flex-end;
  white-space: pre-wrap;
  background: var(--surface-hover);
  border-color: transparent;
}
.theirs {
  align-self: flex-start;
}
div.theirs:not(.bubble) {
  max-width: 100%;
}
.theirs p {
  margin: 0.3rem 0 0;
}
.note {
  color: var(--text-dim);
  font-size: 0.9rem;
}
.sources {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.75rem;
  font-size: 0.9rem;
  color: var(--text-dim);
}
.copy {
  margin-top: 0.4rem;
  font-size: 0.8rem;
  padding: 0.2rem 0.6rem;
  min-height: 0;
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
}
.about {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0.75rem;
}
.empty {
  margin-block: auto;
  text-align: center;
}
.examples {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.5rem;
}
.example {
  font-weight: 400;
}
.ask {
  display: flex;
  gap: 0.5rem;
  align-items: flex-end;
  padding-top: 0.75rem;
}
.ask textarea {
  flex: 1;
  resize: none;
}
.steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem;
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
/* On a narrow screen the list opens with its button. */
@media (max-width: 800px) {
  .assistant {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    height: calc(100vh - 8rem);
    height: calc(100dvh - 8rem);
  }
  .toggle {
    display: inline-flex;
    align-self: flex-start;
  }
  .side-list {
    display: none;
  }
  .side-list.shown {
    display: flex;
    max-height: 45%;
    flex-shrink: 0;
  }
  .talk {
    flex: 1;
  }
}
</style>
