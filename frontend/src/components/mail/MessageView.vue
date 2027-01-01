<script setup lang="ts">
// One message: its text, attachments, what can be done with it, and the AI.
import { computed, ref, watch } from 'vue'
import { api, ApiError, errorText } from '../../api/client'
import { formatDateTime, formatSize, t } from '../../i18n'
import { usePortalModulesStore } from '../../stores/portalModules'
import { addressList, editDraft, fetchBlob, forward, frameDocument, hasRemotePictures, reply, type Draft, type MailFile, type MailFolder, type MailMessage, type MailSummary } from '../../mail'
import DropMenu from '../DropMenu.vue'
import Icon from '../Icon.vue'
import FilePicker from './FilePicker.vue'
import PlanCard, { type Plan } from '../PlanCard.vue'

const props = defineProps<{ message: MailMessage; me: string; folders: MailFolder[]; ai: boolean }>()
const emit = defineEmits<{ compose: [Draft]; changed: [gone: boolean]; back: []; open: [MailSummary] }>()
const modules = usePortalModulesStore()

const problem = ref('')
const notice = ref('')
const pictures = ref(false)
const plain = ref(false)
const saving = ref<MailFile | null>(null)
const answer = ref<{ kind: string; text: string } | null>(null)
const thinking = ref('')
// A meeting or task read out of this message, on a card not yet saved.
const planned = ref<Plan | null>(null)

watch(() => props.message.id, () => {
  problem.value = notice.value = thinking.value = ''
  pictures.value = plain.value = false
  saving.value = null
  answer.value = null
  planned.value = null
})

const url = computed(() => `/portal/email/messages/${props.message.id}`)
const frame = computed(() => frameDocument(props.message.html, pictures.value))
const heading = () => t('mail.wrote', { date: formatDateTime(props.message.date), name: props.message.from.name || props.message.from.email })
const fileURL = (f: MailFile) => `/api${url.value}/files/${f.n}`

async function change(run: () => Promise<unknown>, gone: boolean) {
  problem.value = ''
  try {
    await run()
    emit('changed', gone)
  } catch (e) {
    problem.value = errorText(e, t('mail.failed'))
  }
}
const flag = () => change(() => api.patch(url.value, { flagged: !props.message.flagged }), false)
const unread = () => change(() => api.patch(url.value, { seen: false }), true)
const move = (folder: number) => change(() => api.post(`${url.value}/move`, { folder }), true)
const otherFolders = computed(() => props.folders.filter((f) => f.id !== props.message.folder_id))
function remove() {
  if (props.message.role !== 'trash' || confirm(t('mail.confirmDelete'))) void change(() => api.delete(url.value), true)
}

async function saveToFiles(folder: string) {
  const file = saving.value!
  saving.value = null
  problem.value = notice.value = ''
  try {
    const blob = await fetchBlob(fileURL(file))
    await api.putFile(folder, file.name, new File([blob], file.name))
    notice.value = t('mail.savedToFiles', { name: file.name })
  } catch (e) {
    problem.value = errorText(e, t('mail.filesFailed'))
  }
}

async function ask(kind: 'summary' | 'reply' | 'facts') {
  if (thinking.value) return
  const id = props.message.id
  thinking.value = kind
  answer.value = null
  problem.value = ''
  try {
    const res = await api.post<{ text: string }>('/portal/ai/email', { id, do: kind })
    if (props.message.id === id) answer.value = { kind, text: res.text }
  } catch (e) {
    if (props.message.id !== id) return
    problem.value = why(e)
  } finally {
    if (props.message.id === id) thinking.value = ''
  }
}
async function plan(kind: 'event' | 'task') {
  if (thinking.value) return
  const id = props.message.id
  thinking.value = kind
  planned.value = null
  problem.value = ''
  try {
    const res = await api.post<{ plan: Plan }>('/portal/ai/email-plan', { id, kind })
    if (props.message.id === id) planned.value = res.plan
  } catch (e) {
    if (props.message.id === id) problem.value = why(e)
  } finally {
    if (props.message.id === id) thinking.value = ''
  }
}
const why = (e: unknown) =>
  errorText(e, '') === 'not_ready' ? t('assistant.notReady') : e instanceof ApiError && e.status === 429 ? t('assistant.busy') : t('assistant.failed')

// The suggestion goes into the writing window: the person reads it and sends.
function useReply() {
  const d = reply(props.message, props.me, false, heading())
  d.text = answer.value!.text + d.text
  emit('compose', d)
}
</script>

<template>
  <article class="card message">
    <button type="button" class="secondary back" @click="emit('back')">{{ t('mail.back') }}</button>
    <h2 dir="auto">{{ message.subject || t('mail.noSubject') }}</h2>
    <p class="who">
      <strong><bdi>{{ message.from.name || message.from.email }}</bdi></strong>
      <span v-if="message.from.name" class="dim" dir="ltr">&lt;{{ message.from.email }}&gt;</span>
      <span class="dim">{{ formatDateTime(message.date) }}</span>
    </p>
    <p class="dim small">{{ t('mail.to') }}: <bdi>{{ addressList(message.to_list) }}</bdi></p>
    <p v-if="message.cc_list?.length" class="dim small">{{ t('mail.cc') }}: <bdi>{{ addressList(message.cc_list) }}</bdi></p>

    <p v-if="message.answered_by" class="by small">{{ t('mail.answeredBy', { name: message.answered_by }) }}</p>

    <div class="toolbar">
      <button v-if="message.role === 'drafts'" type="button" @click="emit('compose', editDraft(message))">{{ t('mail.editDraft') }}</button>
      <template v-else>
        <button type="button" @click="emit('compose', reply(message, me, false, heading()))">{{ t('mail.reply') }}</button>
        <button type="button" class="secondary" @click="emit('compose', reply(message, me, true, heading()))">{{ t('mail.replyAll') }}</button>
        <button type="button" class="secondary" @click="emit('compose', forward(message, t('mail.forwarded')))">{{ t('mail.forward') }}</button>
      </template>
      <span class="space"></span>
      <DropMenu v-if="ai" :label="t('mail.ai')" icon="assistant">
        <button type="button" :disabled="!!thinking" @click="ask('summary')">{{ t('mail.summarise') }}</button>
        <button type="button" :disabled="!!thinking" @click="ask('reply')">{{ t('mail.suggestReply') }}</button>
        <button type="button" :disabled="!!thinking" @click="ask('facts')">{{ t('mail.keyFacts') }}</button>
        <hr v-if="modules.calendarAvailable || modules.modules.tasks" />
        <button v-if="modules.calendarAvailable" type="button" :disabled="!!thinking" @click="plan('event')">{{ t('mail.toCalendar') }}</button>
        <button v-if="modules.modules.tasks" type="button" :disabled="!!thinking" @click="plan('task')">{{ t('mail.toTask') }}</button>
      </DropMenu>
      <button type="button" class="secondary icon-button" :class="{ starred: message.flagged }" :aria-pressed="message.flagged" :aria-label="message.flagged ? t('mail.unflag') : t('mail.flag')" :title="message.flagged ? t('mail.unflag') : t('mail.flag')" @click="flag"><Icon name="star" :size="16" /></button>
      <button type="button" class="secondary icon-button" :aria-label="t('mail.delete')" :title="t('mail.delete')" @click="remove"><Icon name="trash" :size="16" /></button>
      <DropMenu :label="t('mail.more')" icon="more" icon-only>
        <button type="button" @click="unread">{{ t('mail.markUnread') }}</button>
        <template v-if="otherFolders.length">
          <hr />
          <p>{{ t('mail.moveTo') }}</p>
          <button v-for="f in otherFolders" :key="f.id" type="button" @click="move(f.id)">{{ f.role ? t(`mail.folder.${f.role}`) : f.name }}</button>
        </template>
      </DropMenu>
    </div>
    <p v-if="thinking" role="status">{{ t('assistant.working') }}</p>
    <div v-if="answer" class="ai" aria-live="polite">
      <p class="answer" dir="auto">{{ answer.text }}</p>
      <p class="dim small">{{ t('mail.aiCheck') }}</p>
      <button v-if="answer.kind === 'reply'" type="button" @click="useReply">{{ t('mail.useReply') }}</button>
    </div>

    <PlanCard v-if="planned" :key="`${message.id}-${planned.kind}`" :offer="planned" :request="message.subject" @cancel="planned = null" />

    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>

    <ul v-if="message.files.length" class="files">
      <li v-for="f in message.files" :key="f.n">
        <Icon name="clip" :size="14" /> <a :href="fileURL(f)" download><bdi>{{ f.name }}</bdi></a> <span class="dim">{{ formatSize(f.size) }}</span>
        <button v-if="modules.fileshareHostname" type="button" class="secondary save" @click="saving = f">{{ t('mail.saveToFiles') }}</button>
      </li>
    </ul>
    <FilePicker v-if="saving" folder @pick="saveToFiles" @cancel="saving = null" />

    <template v-if="message.html">
      <p class="actions small">
        <button type="button" class="secondary" @click="plain = !plain">{{ plain ? t('mail.showFormatted') : t('mail.showPlain') }}</button>
        <button v-if="!plain && !pictures && hasRemotePictures(message.html)" type="button" class="secondary" @click="pictures = true">{{ t('mail.showPictures') }}</button>
      </p>
      <iframe v-if="!plain" :srcdoc="frame" sandbox="allow-popups allow-popups-to-escape-sandbox" :title="t('mail.text')"></iframe>
    </template>
    <p v-if="!message.html || plain" class="body" dir="auto">{{ message.text }}</p>

    <section v-if="message.thread?.length" class="thread">
      <h3>{{ t('mail.conversation') }}</h3>
      <button v-for="m in message.thread" :key="m.id" type="button" class="secondary" :class="{ unread: !m.seen }" @click="emit('open', m)">
        <bdi class="from">{{ m.from_name || m.from_addr }}</bdi>
        <bdi class="dim snippet">{{ m.snippet }}</bdi>
        <span class="dim">{{ formatDateTime(m.date) }}</span>
      </button>
    </section>
  </article>
</template>

<style scoped>
.message { padding: 1rem; min-width: 0; }
h2 { margin: 0 0 0.5rem; overflow-wrap: anywhere; }
.who { display: flex; flex-wrap: wrap; gap: 0.5rem; margin: 0; }
.dim { color: var(--text-dim); }
.small { font-size: 0.82rem; margin: 0.2rem 0; overflow-wrap: anywhere; }
.actions { display: flex; flex-wrap: wrap; gap: 0.4rem; margin: 0.6rem 0; }
.files { list-style: none; padding: 0; }
.files { display: flex; flex-wrap: wrap; gap: 0.5rem; }
.files li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; border: 1px solid var(--border); border-radius: 8px; padding: 0.3rem 0.6rem; overflow-wrap: anywhere; }
.save { font-size: 0.8rem; padding: 0.2rem 0.5rem; }
.toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.35rem; margin: 0.75rem 0; padding-block: 0.6rem; border-block: 1px solid var(--border); }
.space { flex: 1; }
.toolbar :deep(> button), .toolbar :deep(.drop > button) { font-size: 0.82rem; padding: 0.4rem 0.6rem; min-height: 2.1rem; }
.icon-button { display: inline-flex; padding-inline: 0.6rem; }
.starred { color: var(--accent); }
.starred :deep(svg) { fill: currentColor; }
.ai { background: var(--accent-soft); border-radius: 8px; padding: 0.75rem; margin: 0.5rem 0; }
.answer, .body { white-space: pre-wrap; overflow-wrap: anywhere; }
iframe { width: 100%; height: 60vh; border: 1px solid var(--border); border-radius: 8px; background: #fff; }
.thread { display: flex; flex-direction: column; gap: 2px; margin-top: 1rem; border-top: 1px solid var(--border); }
.thread h3 { font-size: 0.9rem; margin: 0.75rem 0 0.25rem; }
.thread button { display: flex; gap: 0.6rem; align-items: baseline; text-align: start; font-weight: 400; font-size: 0.82rem; min-width: 0; }
.thread .from { flex-shrink: 0; max-width: 35%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.thread .snippet { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.thread .unread .from { font-weight: 700; }
.by { color: var(--accent); }
.back { display: none; }
@media (max-width: 900px) { .back { display: inline-block; margin-bottom: 0.5rem; } }
</style>
