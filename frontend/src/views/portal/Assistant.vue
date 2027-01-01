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
import JobCard from '../../components/JobCard.vue'
import WikiCard, { type PageOffer } from '../../components/WikiCard.vue'
import MailCard, { type MailOffer } from '../../components/MailCard.vue'
import FileCard, { type FoundFile } from '../../components/FileCard.vue'
import JobList from '../../components/JobList.vue'
import { active, jobError, jobProblem, jobTime, useJobs, zone, type JobNote, type JobOffer } from '../../jobs'
import ChatList from '../../components/ChatList.vue'
import AnswerText from '../../components/AnswerText.vue'
import { copyText, useChats, type SavedMessage, type WebNote } from '../../chats'
import { usePortalModulesStore } from '../../stores/portalModules'
import { usePortalStore } from '../../stores/portal'
import Icon from '../../components/Icon.vue'

interface Source { path: string; title: string }
interface Passage { page?: number; text: string }
interface Turn { question: string; answer?: string; sources?: Source[]; passages?: Passage[]; partial?: boolean; problem?: string; contact?: Offer; plan?: Plan; request?: string; closed?: boolean; looked?: Looked; unsaved?: boolean; card?: string; job?: JobOffer; typed?: boolean; jobProblem?: string; scheduled?: JobNote; ran?: JobNote; web?: WebNote; byWeb?: boolean; page?: PageOffer; files?: FoundFile[]; mail?: MailOffer }
interface Looked { steps: string[]; facts: Fact[]; waiting?: boolean; unchecked?: boolean; general?: boolean }
type Event =
  | { type: 'chat'; chat: number; title: string }
  | { type: 'unsaved' }
  | { type: 'waiting' | 'tick' | 'done' | 'no_facts' }
  | { type: 'step'; tool: string }
  | { type: 'facts'; facts: Fact[] }
  | { type: 'ask'; text: string }
  | { type: 'opinion'; text: string; unchecked?: boolean; general?: boolean }
  | { type: 'error'; code: 'model' | 'timeout' | WebProblem }
  | ({ type: 'web' } & WebNote)
  | { type: 'offer'; contact?: Offer; plan?: Plan; page?: PageOffer; mail?: MailOffer; request: string }
  | { type: 'files'; files: FoundFile[] }
  | ({ type: 'job' } & JobOffer)

// Opened from the Files page, or in a chat begun there, the questions are
// about that one file.
const route = useRoute()
const router = useRouter()
const query = (name: string) => (typeof route?.query[name] === 'string' ? (route.query[name] as string) : '')
const chatFile = ref('')
const file = computed(() => chatFile.value || query('file'))
const fileName = computed(() => file.value.split('/').pop() ?? '')

const chats = useChats('/portal/ai/chats')
const jobs = useJobs()
const showJobs = ref(false)
const portalModules = usePortalModulesStore()
const portal = usePortalStore()
const title = computed(() => chats.list.find((c) => c.id === chats.current)?.title ?? t('assistant.title'))

// The box grows with what is typed in it.
const input = ref<HTMLTextAreaElement | null>(null)
async function grow() {
  await nextTick()
  const box = input.value
  if (!box) return
  box.style.height = 'auto'
  box.style.height = `${box.scrollHeight}px`
}
const turns = ref<Turn[]>([])
const question = ref('')
const busy = ref(false)
const ready = ref<boolean | null>(null)
const canAddContacts = ref(false)
const canPlan = ref(false)
// With a model big enough the assistant looks through what this person may
// see, and each step is shown.
const think = ref(false)
// The Web button: what is typed is searched for on the web. It is offered only
// where that works, and starts off in every chat.
const canSearch = ref(false)
const webMode = ref(false)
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
  webMode.value = false
  stopper?.abort()
  busy.value = false
  problem.value = ''
  copied.value = -1
  listOpen.value = false
  showJobs.value = false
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
  // One with a new answer is read again, unless an answer is still coming.
  const unseen = chats.list.find((c) => c.id === id)?.unseen
  if (id === chats.current && turns.value.length && (busy.value || !unseen)) {
    listOpen.value = false
    showJobs.value = false
    return
  }
  leave()
  const mine = shown
  chats.current = id
  chats.seen(id)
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
  jobs.load() // its jobs went with it
}
async function rename(id: number, title: string) {
  try {
    await chats.rename(id, title)
  } catch {
    problem.value = t('assistant.failed')
  }
}

type WebProblem = 'web_off' | 'web_down' | 'web_none'
const isWebProblem = (code?: string): code is WebProblem => code === 'web_off' || code === 'web_down' || code === 'web_none'
// An address from a search engine is a link only if it is a web one.
const webLink = (url: string) => /^https?:\/\//i.test(url)

function turnFrom(m: SavedMessage): Turn {
  const d = m.detail ?? {}
  const turn: Turn = { question: m.question, answer: m.answer || undefined, sources: d.sources, passages: d.passages, partial: d.partial, card: d.card, web: d.web, files: d.files }
  if (d.job) {
    if (d.card === 'job') {
      turn.scheduled = d.job
      turn.card = undefined
    } else turn.ran = d.job
  }
  if (d.facts?.length || d.general || d.unchecked) turn.looked = { steps: [], facts: d.facts ?? [], unchecked: d.unchecked, general: d.general }
  if (m.state === 'working') turn.problem = t('chats.working')
  else if (m.state === 'stopped') turn.problem = t('aiThink.stopped')
  else if (d.job && ['no_access', 'not_ready', 'too_small'].includes(d.code ?? '')) turn.problem = jobProblem(d.code!)
  else if (isWebProblem(d.code)) turn.problem = t(`aiWeb.${d.code}`)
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
  // A small model answers from the wiki only.
  if (!think.value) return m.wiki ? [t('chats.examples.wiki')] : []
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
let copiedFor: ReturnType<typeof setTimeout> | undefined
async function copy(i: number, text: string) {
  if (!(await copyText(text))) return
  copied.value = i
  clearTimeout(copiedFor)
  copiedFor = setTimeout(() => (copied.value = -1), 2000)
}
watch(question, grow)

// While a job is waiting, look now and then for its answer.
let looking: ReturnType<typeof setInterval> | undefined
// The chat whose new answer was fetched but could not be shown yet.
let missed = 0
const onScreen = () => chats.list.find((c) => c.id === chats.current)
// A card that still has something typed or chosen in it: saved ones have no
// request left.
const filling = () => turns.value.some((x) => x.job || ((x.contact || x.plan || x.page || x.mail) && !x.closed && x.request !== undefined))
async function lookForResults() {
  const behind = () => onScreen()?.unseen || (!!missed && missed === chats.current)
  if (!jobs.list.some(active) && !behind()) return
  await Promise.all([chats.refresh(), jobs.load()])
  const open = onScreen()
  // The open chat shows its new answer, unless a card in it is being filled in.
  if (!open || !behind() || busy.value || filling()) return
  const mine = shown
  try {
    const found = await chats.open(open.id)
    if (mine !== shown) return
    // Fetching marked it read, so it is remembered here.
    if (busy.value || filling()) {
      missed = open.id
      return
    }
    missed = 0
    chats.seen(open.id)
    turns.value = found.messages.map(turnFrom)
    scroll()
  } catch {
    // The dot stays, and opening the chat reads it.
  }
}
onBeforeUnmount(() => clearInterval(looking))

onMounted(async () => {
  chats.load()
  jobs.load()
  looking = setInterval(lookForResults, 30_000)
  if (Number(query('chat'))) openChat(Number(query('chat')))
  try {
    const status = await api.get<{ ready: boolean; think?: boolean; contacts?: boolean; calendar?: boolean; tasks?: boolean; web?: boolean }>('/portal/ai/status')
    ready.value = status.ready
    think.value = !!status.think
    canSearch.value = !!status.web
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
    case 'files': turn.files = e.files; break
    case 'web': turn.web = { query: e.query, sources: e.sources }; break
    case 'error': turn.problem = t(isWebProblem(e.code) ? `aiWeb.${e.code}` : e.code === 'timeout' ? 'aiThink.errorTimeout' : 'aiThink.errorModel'); break
    case 'offer':
      turn.contact = e.contact
      turn.plan = e.plan
      turn.page = e.page
      turn.mail = e.mail
      turn.request = e.request
      break
    case 'job':
      turn.job = { task: e.task, run_at: e.run_at, daily: e.daily }
  }
}

// waitingCard is a contact or event still waiting for Save, which the next
// message can add to.
const waitingCard = () => turns.value.slice(0, -1).reverse().find((x) => (x.contact || x.plan) && !x.closed && x.request)

// Which chat the next question belongs to.
const inChat = () => (chats.current ? { chat: chats.current } : {})

async function lookThrough(text: string, turn: Turn, now = false) {
  turn.looked = { steps: [], facts: [] }
  const mine = shown
  const waiting = waitingCard()
  let done = false
  stopper = new AbortController()
  const signal = stopper.signal
  try {
    await api.stream<Event>('/portal/ai/think', { question: text, today: today(), zone: zone(), ...(now ? { now_ok: true } : {}), ...(turn.byWeb ? { web: true } : {}), ...inChat(), ...(waiting && !turn.byWeb ? { pending: waiting.request } : {}) }, (e) => {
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
  turns.value.push({ question: text, byWeb: !file.value && webMode.value })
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

async function answerNow(turn: Turn) {
  if (busy.value) return
  turn.job = undefined
  const mine = shown
  busy.value = true
  try {
    await lookThrough(turn.question, turn, true)
  } catch (e) {
    if (mine !== shown) return
    if (gone(e)) lost(chats.current)
    else turn.problem = why(e)
  } finally {
    if (mine === shown) {
      busy.value = false
      scroll()
    }
  }
}

// The Schedule button: for a sentence the assistant did not read a time in.
function schedule() {
  const text = question.value.trim()
  if (!text || busy.value) return
  // The job runs from these words, so they have to say that it searches.
  const task = webMode.value && !/^(search|look up|find)\b.*\b(web|online|internet)\b/i.test(text) ? `search the web for ${text}` : text
  turns.value.push({ question: text, job: { task, run_at: '', daily: false }, typed: true, byWeb: webMode.value })
  question.value = ''
  scroll()
}

async function confirmJob(turn: Turn, job: JobOffer) {
  const mine = shown
  turn.jobProblem = undefined
  try {
    const res = await jobs.add({ ...job, chat: chats.current })
    if (mine !== shown) return
    turn.job = undefined
    turn.question = job.task
    turn.scheduled = { run_at: job.run_at, daily: job.daily }
    chats.started(res.chat, res.title)
    address(res.chat)
    jobs.load()
  } catch (e) {
    if (mine !== shown) return
    if (gone(e)) lost(chats.current)
    else turn.jobProblem = jobError(e)
  }
}

function cancelJob(turn: Turn) {
  if (turn.typed) question.value ||= turn.question
  turns.value = turns.value.filter((x) => x !== turn)
}

async function changeJob(what: 'stop' | 'remove', id: number) {
  try {
    await jobs[what](id)
  } catch {
    problem.value = t('assistant.failed')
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

// The files an answer stands on: those it cites, or all it was shown.
function filesUsed(x: Turn): FoundFile[] {
  const cited = new Set([...(x.answer ?? '').matchAll(/\[([\d, ]+)\]/g)].flatMap((m) => m[1].split(',').map(Number)))
  const found = (x.looked?.facts ?? []).filter((f) => f.code === 'file_match' && f.params?.path)
  const used = found.filter((f) => cited.has(f.n))
  return [...new Map((used.length ? used : found).map((f) => [f.params!.path, { path: f.params!.path }])).values()]
}

// The messages an answer stands on, opened on the Mail page.
const MAIL_FACTS = ['mail_match', 'mail_file_match', 'mail_unread', 'mail_waiting']
function mailUsed(x: Turn) {
  const cited = new Set([...(x.answer ?? '').matchAll(/\[([\d, ]+)\]/g)].flatMap((m) => m[1].split(',').map(Number)))
  const found = (x.looked?.facts ?? []).filter((f) => MAIL_FACTS.includes(f.code) && f.params?.id)
  const used = found.filter((f) => cited.has(f.n))
  return [...new Map((used.length ? used : found).map((f) => [f.params!.id, { id: f.params!.id, from: f.params!.from, subject: f.params!.subject }])).values()].slice(0, 5)
}

const wikiPage = (path: string) => ({ name: 'portal-wiki', params: { pathMatch: path.split('/') } })
</script>

<template>
  <div class="assistant">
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
    >
      <button type="button" class="secondary my-jobs" @click="showJobs = true; listOpen = false">
        <Icon name="clock" :size="16" /> {{ t('jobs.mine') }}
      </button>
    </ChatList>
    <section class="talk">
      <header class="bar">
        <button type="button" class="secondary toggle" :aria-expanded="listOpen" @click="listOpen = !listOpen">{{ t('chats.title') }}</button>
        <h1 dir="auto">{{ title }}</h1>
        <p v-if="file" class="about">
          <Icon name="file" :size="14" />
          {{ t('assistant.aboutFile') }} <strong><bdi>{{ fileName }}</bdi></strong>
          <button type="button" class="secondary" @click="fresh">{{ t('assistant.askWiki') }}</button>
        </p>
      </header>
      <p v-if="ready === false" class="column" role="status">{{ t('assistant.notReady') }}</p>
      <p v-if="problem" role="alert" class="column error-message">{{ problem }}</p>

      <div v-if="showJobs" class="log">
        <JobList class="column" :jobs="jobs.list" @close="showJobs = false" @open="openChat" @stop="changeJob('stop', $event)" @remove="changeJob('remove', $event)" />
      </div>
      <div v-show="!showJobs" ref="log" class="log" aria-live="polite">
        <div v-if="!turns.length" class="empty column">
          <span class="avatar big"><Icon name="assistant" :size="26" /></span>
          <h2>{{ t('chats.greeting', { name: portal.username ?? '' }) }}</h2>
          <p class="hint">{{ file ? t('assistant.fileIntro') : t(think ? 'assistant.introThink' : 'assistant.intro') }}</p>
          <div v-if="!file && ready" class="examples">
            <button v-for="x in examples" :key="x" type="button" class="secondary example" @click="askExample(x)">{{ x }}</button>
          </div>
        </div>
        <div v-for="(x, i) in turns" :key="i" class="turn column">
          <p v-if="x.ran" class="note ran">{{ t('jobs.ran', { when: jobTime(x.ran.run_at) }) }}</p>
          <p class="bubble mine" dir="auto">{{ x.question }}</p>
          <JobCard v-if="x.job" :offer="x.job" :able="think" :typed="x.typed" :problem="x.jobProblem" class="bubble theirs" @confirm="confirmJob(x, $event)" @cancel="cancelJob(x)" @now="answerNow(x)" />
          <ContactCard v-else-if="x.contact && !x.closed" :offer="x.contact" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
          <PlanCard v-else-if="x.plan && !x.closed" :offer="x.plan" :request="x.request ?? x.question" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
          <WikiCard v-else-if="x.page && !x.closed" :offer="x.page" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
          <MailCard v-else-if="x.mail && !x.closed" :offer="x.mail" class="bubble theirs" @cancel="x.closed = true" @saved="x.request = undefined" />
          <div v-else-if="x.files || x.answer || x.problem || x.card || x.scheduled || x.looked?.facts.length || (busy && i === turns.length - 1)" class="theirs">
            <span class="avatar"><Icon name="assistant" :size="16" /></span>
            <div class="said">
            <p v-if="x.web" class="note">{{ t('aiWeb.searched', { query: x.web.query }) }}</p>
            <template v-if="x.files">
              <p v-if="!x.files.length">{{ t('assistant.noSuchFile') }}</p>
              <FileCard v-for="f in x.files" :key="f.path" :file="f" />
            </template>
            <AnswerText v-else-if="x.answer" :text="x.answer" />
            <p v-if="x.web && x.answer" class="note">{{ t('aiWeb.note') }}</p>
            <p v-if="x.web?.sources?.length" class="sources">
              {{ t('assistant.sources') }}
              <template v-for="(s, n) in x.web.sources" :key="n">
                <a v-if="webLink(s.url)" :href="s.url" target="_blank" rel="noopener noreferrer"><bdi>[{{ n + 1 }}] {{ s.title || s.url }}</bdi></a>
                <span v-else><bdi>[{{ n + 1 }}] {{ s.title }}</bdi></span>
              </template>
            </p>
            <p v-if="x.card" class="note">{{ t(`chats.card.${x.card}`) }}</p>
            <p v-if="x.scheduled" class="note">
              {{ t('jobs.scheduled', { when: jobTime(x.scheduled.run_at) }) }}<template v-if="x.scheduled.daily"> · {{ t('jobs.everyDay') }}</template>
            </p>
            <p v-if="x.problem">{{ x.problem }}</p>
            <template v-if="busy && i === turns.length - 1">
              <p role="status" class="thinking"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ x.looked?.waiting ? t('aiThink.waiting') : x.looked ? t('aiThink.looking') : file ? t('assistant.readingFile') : t('assistant.working') }}</p>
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
            <FileCard v-for="f in filesUsed(x)" :key="f.path" :file="f" />
            <p v-if="x.looked && pagesUsed(x).length" class="sources">
              {{ t('assistant.sources') }}
              <router-link v-for="s in pagesUsed(x)" :key="s.path" :to="wikiPage(s.path)"><bdi>{{ s.title }}</bdi></router-link>
            </p>
            <p v-if="x.answer && mailUsed(x).length" class="sources mail-used">
              {{ t('assistant.fromMail') }}
              <router-link v-for="m in mailUsed(x)" :key="m.id" :to="{ name: 'portal-mail', query: { message: m.id } }"><bdi>{{ m.from }}: {{ m.subject || t('mail.noSubject') }}</bdi></router-link>
            </p>
            <p v-if="x.sources?.length" class="sources">
              {{ t('assistant.sources') }}
              <router-link v-for="s in x.sources" :key="s.path" :to="wikiPage(s.path)"><bdi>{{ s.title }}</bdi></router-link>
            </p>
            <p v-if="x.unsaved" class="note">{{ t('chats.unsaved') }}</p>
            <button v-if="x.answer && !x.files" type="button" class="copy" @click="copy(i, x.answer)"><Icon :name="copied === i ? 'check' : 'copy'" :size="14" /> {{ copied === i ? t('chats.copied') : t('chats.copy') }}</button>
            </div>
          </div>
        </div>
      </div>

      <form class="ask column" @submit.prevent="ask">
        <div class="composer">
          <textarea
            ref="input"
            v-model="question"
            rows="1"
            maxlength="1000"
            dir="auto"
            :aria-label="t('assistant.question')"
            :placeholder="t(webMode ? 'aiWeb.ask' : 'assistant.question')"
            @keydown.enter.exact.prevent="ask"
          ></textarea>
          <button v-if="!file && ready && think && canSearch" type="button" class="secondary web" :class="{ on: webMode }" :aria-pressed="webMode" :title="t('aiWeb.title')" @click="webMode = !webMode">{{ t('aiWeb.button') }}</button>
          <button v-if="!file && ready" type="button" class="round secondary schedule" :aria-label="t('jobs.schedule')" :title="t('jobs.schedule')" :disabled="busy || !question.trim()" @click="schedule"><Icon name="clock" :size="18" /></button>
          <button v-if="busy && think && !file" type="button" class="round stop" :aria-label="t('aiThink.stop')" :title="t('aiThink.stop')" @click="stopper?.abort()"><Icon name="stop" :size="18" /></button>
          <button v-else type="submit" class="round" :aria-label="t('assistant.ask')" :title="t('assistant.ask')" :disabled="busy || !question.trim() || ready === false || (!file && ready === null)"><Icon name="send" :size="18" /></button>
        </div>
        <p class="disclaimer">{{ t('chats.disclaimer') }}</p>
      </form>
    </section>
  </div>
</template>

<style scoped>
.assistant {
  display: grid;
  grid-template-columns: 18rem minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  height: 100vh;
  height: 100dvh;
}
.side-list {
  background: var(--surface);
  border-inline-end: 1px solid var(--border);
  padding: 1rem 0.75rem;
}
.talk {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
/* Everything that is read sits in one column in the middle. */
.column {
  box-sizing: border-box;
  width: 100%;
  max-width: 72rem;
  margin-inline: auto;
  padding-inline: 2rem;
}
.bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 1rem;
  padding: 0.85rem 1.5rem;
  border-bottom: 1px solid var(--border);
}
.bar h1 {
  margin: 0;
  font-size: 1.05rem;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.toggle {
  display: none;
}
.about {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0.5rem;
  margin: 0;
  font-size: 0.85rem;
  color: var(--text-dim);
}
.log {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  padding-block: 1.5rem;
  gap: 1.75rem;
  font-size: 1rem;
}
.turn {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  flex-shrink: 0;
}
.bubble {
  margin: 0;
  padding: 0.7rem 1.1rem;
  border-radius: 20px;
  max-width: 75%;
  overflow-wrap: anywhere;
}
.mine {
  align-self: flex-end;
  white-space: pre-wrap;
  background: var(--accent-soft);
}
/* A card to save: it keeps its frame. */
.theirs.bubble {
  align-self: flex-start;
  border: 1px solid var(--border);
  background: var(--surface);
}
div.theirs:not(.bubble) {
  display: flex;
  gap: 0.9rem;
  align-items: flex-start;
}
.said {
  min-width: 0;
  flex: 1;
  padding-top: 0.2rem;
}
.said p {
  margin: 0.4rem 0 0;
}
.avatar {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: 50%;
  color: var(--accent);
  background: var(--accent-soft);
}
.avatar.big {
  width: 3.5rem;
  height: 3.5rem;
}
.thinking {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  color: var(--text-dim);
}
.dots {
  display: inline-flex;
  gap: 4px;
}
.dots i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  animation: blink 1.2s infinite ease-in-out;
}
.dots i:nth-child(2) {
  animation-delay: 0.2s;
}
.dots i:nth-child(3) {
  animation-delay: 0.4s;
}
@keyframes blink {
  0%, 80%, 100% { opacity: 0.25; }
  40% { opacity: 1; }
}
@media (prefers-reduced-motion: reduce) {
  .dots i { animation: none; }
}
.note {
  color: var(--text-dim);
  font-size: 0.85rem;
}
.sources {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
  font-size: 0.85rem;
  color: var(--text-dim);
}
.sources a {
  padding: 0.2rem 0.7rem;
  border: 1px solid var(--border);
  border-radius: 99px;
  background: var(--surface);
  text-decoration: none;
}
.copy {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  margin-top: 0.6rem;
  padding: 0.25rem 0.5rem;
  font-size: 0.8rem;
  font-weight: 500;
  color: var(--text-dim);
  background: transparent;
}
.copy:hover:not(:disabled) {
  color: var(--text);
  background: var(--surface-hover);
}
.passages {
  margin-top: 0.6rem;
  font-size: 0.9rem;
}
.passages summary {
  cursor: pointer;
  color: var(--text-dim);
}
.passages blockquote {
  margin: 0.5rem 0 0;
  padding-inline-start: 0.75rem;
  border-inline-start: 3px solid var(--border);
}
.passages .note {
  display: block;
}
.empty {
  margin-block: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.75rem;
  text-align: center;
}
.empty h2 {
  margin: 0;
  font-size: 1.7rem;
}
.empty p {
  margin: 0;
  max-width: 34rem;
}
.examples {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr));
  gap: 0.75rem;
  width: 100%;
  max-width: 44rem;
  margin-top: 1rem;
}
.example {
  padding: 1rem 1.1rem;
  border-radius: 14px;
  font-weight: 500;
  text-align: start;
}
.ask {
  padding-bottom: 0.75rem;
}
.composer {
  display: flex;
  align-items: flex-end;
  gap: 0.5rem;
  padding: 0.55rem 0.6rem;
  padding-inline-start: 1.1rem;
  background: var(--surface);
  border: 1px solid var(--border-strong);
  border-radius: 26px;
  box-shadow: var(--shadow-card);
}
.composer:focus-within {
  border-color: var(--accent);
}
.composer .web {
  align-self: center;
  border-radius: 999px;
  padding: 0.35rem 0.8rem;
}
.composer .web.on {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-contrast);
}
/* The frame around it is the box; the text area itself has none. */
.composer textarea {
  flex: 1;
  min-width: 0;
  max-height: 12rem;
  padding: 0.5rem 0;
  border: 0;
  outline: 0;
  resize: none;
  background: transparent;
  box-shadow: none;
  font-size: 1rem;
  line-height: 1.4;
}
.round {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  width: 2.4rem;
  height: 2.4rem;
  padding: 0;
  border-radius: 50%;
}
.disclaimer {
  margin: 0.4rem 0 0;
  text-align: center;
  font-size: 0.75rem;
  color: var(--text-faint);
}
.steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}
.steps span {
  padding: 0.2rem 0.65rem;
  border-radius: 99px;
  background: var(--surface-hover);
  font-size: 0.8rem;
  color: var(--text-dim);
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
  }
  .toggle {
    display: inline-flex;
  }
  .side-list {
    display: none;
  }
  .side-list.shown {
    display: flex;
    max-height: 45%;
    flex-shrink: 0;
    order: 2;
    border-inline-end: 0;
    border-bottom: 1px solid var(--border);
  }
  .talk {
    display: contents;
  }
  .bar {
    order: 1;
    padding: 0.5rem 0.9rem;
    flex-shrink: 0;
  }
  .talk > :not(.bar) {
    order: 3;
  }
  .column {
    padding-inline: 0.9rem;
  }
  .bubble {
    max-width: 90%;
  }
  .examples {
    grid-template-columns: minmax(0, 1fr);
  }
  .empty h2 {
    font-size: 1.3rem;
  }
}
/* Under the phone's top bar, which the employee pages have from 700px down. */
@media (max-width: 700px) {
  .assistant {
    height: calc(100vh - 106px);
    height: calc(100dvh - 106px);
  }
}
</style>
