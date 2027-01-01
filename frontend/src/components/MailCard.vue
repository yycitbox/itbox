<script setup lang="ts">
// A mail the assistant was asked to write. Everything can be corrected here, and
// nothing leaves until Send, which is the Mail page's own request with the
// person's own session.
import { onMounted, ref } from 'vue'
import { api, errorText } from '../api/client'
import { t } from '../i18n'
import { resign, type MailAccount } from '../mail'

export interface MailOffer { to: string; subject: string; text: string; account?: number; reply_to?: number; choices?: string[] }

const props = defineProps<{ offer: MailOffer }>()
const emit = defineEmits<{ cancel: []; saved: [] }>()

const to = ref(props.offer.to)
const subject = ref(props.offer.subject)
const text = ref(props.offer.text)
const account = ref(props.offer.account ?? 0)
const accounts = ref<MailAccount[]>([])
const state = ref<'new' | 'sending' | 'sent' | 'draft'>('new')
const problem = ref('')

// The signature of the mailbox it goes from, shown so it can be changed.
let signature = ''
function sign() {
  const next = accounts.value.find((a) => a.id === account.value)?.signature ?? ''
  text.value = resign(text.value, signature, next, t('mail.forwarded'))
  signature = next
}

onMounted(async () => {
  try {
    accounts.value = (await api.get<{ accounts: MailAccount[] | null }>('/portal/email/setup')).accounts ?? []
    account.value ||= accounts.value[0]?.id ?? 0
    sign()
  } catch {
    // The account named on the card is used.
  }
})

async function send(draft: boolean) {
  if (state.value !== 'new' || (!draft && !to.value.trim())) return
  state.value = 'sending'
  problem.value = ''
  try {
    await api.post('/portal/email/send', {
      account: account.value,
      ...(props.offer.reply_to ? { reply_to: props.offer.reply_to } : {}),
      to: to.value,
      subject: subject.value,
      text: text.value,
      draft,
    })
    state.value = draft ? 'draft' : 'sent'
    emit('saved')
  } catch (e) {
    // Everything typed stays, to try again.
    state.value = 'new'
    problem.value = errorText(e, t('mail.sendFailed'))
  }
}
</script>

<template>
  <div class="mail-card">
    <p v-if="state === 'sent' || state === 'draft'" role="status">
      {{ state === 'sent' ? t('mail.sent') : t('mail.draftSaved') }}
      <router-link :to="{ name: 'portal-mail' }">{{ t('mail.title') }}</router-link>
    </p>
    <form v-else @submit.prevent="send(false)">
      <p class="note">{{ offer.reply_to ? t('mailCard.reply') : t('mailCard.new') }}</p>
      <label v-if="accounts.length > 1">
        {{ t('mail.from') }}
        <select v-model="account" :disabled="!!offer.reply_to" @change="sign">
          <option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.address }}</option>
        </select>
      </label>
      <label>
        {{ t('mail.to') }}
        <input v-model="to" type="text" list="mail-card-to" autocomplete="off" dir="ltr" />
        <datalist id="mail-card-to"><option v-for="c in offer.choices" :key="c" :value="c" /></datalist>
      </label>
      <label>{{ t('mail.subject') }}<input v-model="subject" type="text" maxlength="500" dir="auto" /></label>
      <textarea v-model="text" rows="8" dir="auto" :aria-label="t('mail.text')"></textarea>
      <p v-if="offer.reply_to" class="note">{{ t('mail.aiCheck') }}</p>
      <p v-if="problem" role="alert" class="error-message">{{ problem }}</p>
      <div class="buttons">
        <button type="submit" :disabled="!to.trim() || state === 'sending'">{{ t('mail.send') }}</button>
        <button type="button" class="secondary" :disabled="state === 'sending'" @click="send(true)">{{ t('mail.saveDraft') }}</button>
        <button type="button" class="secondary" :disabled="state === 'sending'" @click="emit('cancel')">{{ t('common.cancel') }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.mail-card form { display: flex; flex-direction: column; gap: 0.5rem; }
label { display: flex; flex-direction: column; gap: 0.25rem; font-size: 0.85rem; color: var(--text-dim); }
textarea { resize: vertical; }
.note { margin: 0; font-size: 0.85rem; color: var(--text-dim); }
.buttons { display: flex; flex-wrap: wrap; gap: 0.5rem; }
</style>
