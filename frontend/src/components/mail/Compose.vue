<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { api, ApiError, errorText } from '../../api/client'
import { t } from '../../i18n'
import { usePortalModulesStore } from '../../stores/portalModules'
import type { Contact } from '../../api/types'
import { fetchBlob, htmlToText, resign, splitMail, textToHtml, toBase64, type Draft, type MailAccount } from '../../mail'
import DropMenu from '../DropMenu.vue'
import FilePicker from './FilePicker.vue'
import RichText from './RichText.vue'

const props = defineProps<{ start: Draft; accounts: MailAccount[]; ai?: boolean }>()
const emit = defineEmits<{ done: [notice: string]; cancel: [] }>()
const modules = usePortalModulesStore()

const d = reactive<Draft>({ ...props.start, kept: [...props.start.kept] })
const added = ref<{ name: string; type: string; data: string; size: number }[]>([])
const picking = ref(false)
const busy = ref(false)
const problem = ref('')
const showCopies = ref(!!(d.cc || d.bcc))
// What the person writes is in the formatting box. The signature and the
// message quoted below a reply, or passed on, are plain text under it.
// An empty line is kept in a message as <p><br></p>, which the writing box
// would read as two.
const saved = props.start.draft_id ? props.start.html?.replace(/<br\s*\/?>(?=\s*<\/p>)/g, '') : undefined
const first = saved ? { own: '', rest: '' } : splitMail(props.start.text, t('mail.forwarded'))
const written = ref(saved || textToHtml(first.own))
const rest = ref(first.rest)

// The signature of the mailbox written from. A saved draft is left as it is.
let signature = ''
function sign() {
  const next = props.accounts.find((a) => a.id === d.account)?.signature ?? ''
  rest.value = resign(rest.value && `\n\n${rest.value}`, signature, next, t('mail.forwarded')).replace(/^\n+/, '')
  signature = next
}
if (!d.draft_id) sign()
const own = computed(() => htmlToText(written.value).trim())
function wholeText() {
  const words = htmlToText(written.value)
  return rest.value ? `${words.trimEnd()}\n\n${rest.value}` : words
}
// Only a message with formatting is sent with a formatted form.
function wholeHTML() {
  if (!/<(strong|em|b|i|u|ul|ol|a|blockquote)[\s>]/.test(written.value)) return ''
  return rest.value ? `${written.value}<p></p>${textToHtml(rest.value)}` : written.value
}
// What the window opened with, to tell whether closing would lose anything.
const state = () => JSON.stringify([written.value, rest.value])
let opened = state()
watch(() => d.account, () => {
  const untouched = state() === opened
  sign()
  if (untouched) opened = state()
})
const LIMIT = 15 * 1024 * 1024
const size = computed(() => [...d.kept, ...added.value].reduce((n, f) => n + f.size, 0))

const contacts = ref<string[]>([])
if (modules.contactsAvailable) {
  api.get<{ contacts: Contact[] | null }>('/portal/contacts')
    .then((r) => (contacts.value = (r.contacts ?? []).flatMap((c) => c.emails.map((e) => e.value))))
    .catch(() => {})
}
// A list of addresses: suggest a contact for the one being typed.
function suggestions(value: string) {
  const at = Math.max(value.lastIndexOf(','), value.lastIndexOf(';')) + 1
  const before = value.slice(0, at)
  const typing = value.slice(at).trim().toLowerCase()
  if (!typing) return []
  return contacts.value.filter((c) => c.toLowerCase().includes(typing)).slice(0, 8).map((c) => `${before}${before ? ' ' : ''}${c}`)
}

async function add(name: string, blob: Blob) {
  if (size.value + blob.size > LIMIT) {
    problem.value = t('mail.tooBig')
    return
  }
  added.value.push({ name, type: blob.type, data: await toBase64(blob), size: blob.size })
}
async function chosen(e: Event) {
  const input = e.target as HTMLInputElement
  problem.value = ''
  for (const f of input.files ?? []) await add(f.name, f)
  input.value = ''
}
async function fromFiles(path: string, name: string) {
  picking.value = false
  problem.value = ''
  try {
    await add(name, await fetchBlob(`/api/portal/files/download?path=${encodeURIComponent(path)}`))
  } catch {
    problem.value = t('mail.filesFailed')
  }
}

const why = (e: unknown) =>
  errorText(e, '') === 'not_ready' ? t('assistant.notReady') : e instanceof ApiError && e.status === 429 ? t('assistant.busy') : t('assistant.failed')
const LANGUAGES = [['en', 'English'], ['es', 'Español'], ['fr', 'Français'], ['fa', 'فارسی']]
const suggestion = ref('')
const helping = ref(false)
async function help(kind: 'fix' | 'shorten' | 'translate', to?: string) {
  if (helping.value || !own.value) return
  helping.value = true
  suggestion.value = ''
  problem.value = ''
  try {
    suggestion.value = (await api.post<{ text: string }>('/portal/ai/write', { text: own.value, do: kind, ...(to ? { to } : {}) })).text
  } catch (e) {
    problem.value = why(e)
  } finally {
    helping.value = false
  }
}
// An answer not yet begun can be written for the person to start from.
async function suggestReply() {
  if (helping.value || !d.reply_to) return
  helping.value = true
  suggestion.value = ''
  problem.value = ''
  try {
    suggestion.value = (await api.post<{ text: string }>('/portal/ai/email', { id: d.reply_to, do: 'reply' })).text
  } catch (e) {
    problem.value = why(e)
  } finally {
    helping.value = false
  }
}
const picker = ref<HTMLInputElement | null>(null)
function take() {
  written.value = textToHtml(suggestion.value)
  suggestion.value = ''
}

async function submit(draft: boolean) {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    const { kept, html: _, ...fields } = d
    const res = await api.post<{ warning?: string } | undefined>('/portal/email/send', {
      ...fields,
      text: wholeText(),
      html: wholeHTML(),
      keep: kept.map((f) => f.n),
      files: added.value.map(({ name, type, data }) => ({ name, type, data })),
      draft,
    })
    emit('done', draft ? t('mail.draftSaved') : res?.warning ? t('mail.sentNoCopy') : t('mail.sent'))
  } catch (e) {
    // Everything typed stays, to try again.
    problem.value = errorText(e, t('mail.sendFailed'))
  } finally {
    busy.value = false
  }
}
// Something typed or attached that closing this would lose.
const dirty = () =>
  added.value.length > 0 || d.kept.length !== props.start.kept.length ||
  (['to', 'cc', 'bcc', 'subject'] as const).some((k) => d[k] !== props.start[k]) || state() !== opened
const mayLeave = () => !dirty() || confirm(t('mail.discard'))
function discard() {
  if (mayLeave()) emit('cancel')
}
defineExpose({ mayLeave })
</script>

<template>
  <form class="card compose" @submit.prevent="submit(false)">
    <label v-if="accounts.length > 1">
      {{ t('mail.from') }}
      <select v-model="d.account" :disabled="!!(d.reply_to || d.forward_of || d.draft_id)">
        <option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.address }}</option>
      </select>
    </label>
    <label>
      {{ t('mail.to') }}
      <input v-model="d.to" type="text" list="mail-to" autocomplete="off" dir="ltr" />
      <datalist id="mail-to"><option v-for="s in suggestions(d.to)" :key="s" :value="s" /></datalist>
    </label>
    <button v-if="!showCopies" type="button" class="secondary link" @click="showCopies = true">{{ t('mail.addCopies') }}</button>
    <template v-else>
      <label>{{ t('mail.cc') }}<input v-model="d.cc" type="text" list="mail-cc" autocomplete="off" dir="ltr" /></label>
      <datalist id="mail-cc"><option v-for="s in suggestions(d.cc)" :key="s" :value="s" /></datalist>
      <label>{{ t('mail.bcc') }}<input v-model="d.bcc" type="text" list="mail-bcc" autocomplete="off" dir="ltr" /></label>
      <datalist id="mail-bcc"><option v-for="s in suggestions(d.bcc)" :key="s" :value="s" /></datalist>
    </template>
    <label>{{ t('mail.subject') }}<input v-model="d.subject" type="text" maxlength="500" dir="auto" /></label>
    <RichText v-model="written" :label="t('mail.text')" />
    <textarea v-if="rest" v-model="rest" :rows="Math.min(8, rest.split('\n').length + 1)" :aria-label="t('mail.below')" dir="auto"></textarea>

    <p v-if="helping" role="status">{{ t('assistant.working') }}</p>
    <div v-if="suggestion" class="suggestion" aria-live="polite">
      <p class="answer" dir="auto">{{ suggestion }}</p>
      <p class="actions">
        <button type="button" @click="take">{{ t('mail.useText') }}</button>
        <button type="button" class="secondary" @click="suggestion = ''">{{ t('mail.keepMine') }}</button>
      </p>
    </div>

    <ul v-if="d.kept.length || added.length" class="files">
      <li v-for="(f, i) in d.kept" :key="`k${f.n}`">📎 <bdi>{{ f.name }}</bdi> <button type="button" class="secondary" @click="d.kept.splice(i, 1)">{{ t('mail.removeFile') }}</button></li>
      <li v-for="(f, i) in added" :key="`a${i}`">📎 <bdi>{{ f.name }}</bdi> <button type="button" class="secondary" @click="added.splice(i, 1)">{{ t('mail.removeFile') }}</button></li>
    </ul>
    <FilePicker v-if="picking" @pick="fromFiles" @cancel="picking = false" />
    <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
    <div class="actions send-row">
      <button type="submit" :disabled="busy">{{ t('mail.send') }}</button>
      <button type="button" class="secondary" :disabled="busy" @click="submit(true)">{{ t('mail.saveDraft') }}</button>
      <button type="button" class="secondary" :disabled="busy" @click="discard">{{ t('common.cancel') }}</button>
      <span class="space"></span>
      <input ref="picker" type="file" multiple hidden :aria-label="t('mail.attach')" @change="chosen" />
      <DropMenu v-if="modules.fileshareHostname" :label="t('mail.attach')" icon="clip" up>
        <button type="button" @click="picker?.click()">{{ t('mail.fromComputer') }}</button>
        <button type="button" @click="picking = true">{{ t('mail.attachFromFiles') }}</button>
      </DropMenu>
      <button v-else type="button" class="secondary" @click="picker?.click()">{{ t('mail.attach') }}</button>
      <DropMenu v-if="ai" :label="t('mail.ai')" icon="assistant" up>
        <template v-if="own">
          <button type="button" :disabled="helping" @click="help('fix')">{{ t('mail.fix') }}</button>
          <button type="button" :disabled="helping" @click="help('shorten')">{{ t('mail.shorten') }}</button>
          <hr />
          <p>{{ t('mail.translate') }}</p>
          <button v-for="[code, name] in LANGUAGES" :key="code" type="button" :disabled="helping" @click="help('translate', code)">{{ name }}</button>
        </template>
        <template v-else>
          <button v-if="d.reply_to" type="button" :disabled="helping" @click="suggestReply">{{ t('mail.suggestReply') }}</button>
          <p>{{ t('mail.writeFirst') }}</p>
        </template>
      </DropMenu>
    </div>
  </form>
</template>

<style scoped>
.compose { padding: 1rem; display: flex; flex-direction: column; gap: 0.6rem; }
label { display: flex; flex-direction: column; gap: 0.25rem; font-size: 0.85rem; color: var(--text-dim); }
textarea { resize: vertical; }
.files { list-style: none; margin: 0; padding: 0; }
.actions { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; margin: 0; }
.link { align-self: flex-start; }
.space { flex: 1; }
.send-row { gap: 0.35rem; }
.send-row :deep(> button), .send-row :deep(.drop > button) { font-size: 0.82rem; padding: 0.4rem 0.6rem; min-height: 2.1rem; }
.suggestion { background: var(--accent-soft); border-radius: 8px; padding: 0.75rem; }
.answer { white-space: pre-wrap; overflow-wrap: anywhere; margin: 0 0 0.5rem; }
</style>
