<script setup lang="ts">
// A wiki page the assistant was asked to make. Everything can be corrected
// here, and nothing exists until Create, which is the Wiki's own request with
// the person's own session. It never replaces a page that is already there.
import { computed, onMounted, ref } from 'vue'
import { api, ApiError } from '../api/client'
import { t } from '../i18n'

export interface PageOffer { title: string; under?: string; text?: string }

const props = defineProps<{ offer: PageOffer }>()
const emit = defineEmits<{ cancel: []; saved: [] }>()

const title = ref(props.offer.title)
const text = ref(props.offer.text ?? '')
const under = ref(props.offer.under ?? '')
const pages = ref<{ path: string; title: string }[]>([])
const state = ref<'new' | 'saving' | 'saved' | 'exists' | 'failed'>('new')

// The pages and the folders above them. One that is named but not there yet can
// still be filed under.
const folders = computed(() => [...new Set(pages.value.flatMap((p) => p.path.split('/').map((_, i, all) => all.slice(0, i + 1).join('/'))))].sort())
const places = computed(() => {
  const found = folders.value
  return under.value && !found.includes(under.value) ? [under.value, ...found] : found
})

onMounted(async () => {
  try {
    pages.value = (await api.get<{ pages: { path: string; title: string }[] | null }>('/portal/wiki/pages')).pages ?? []
    const said = under.value.toLowerCase()
    const match = said && (pages.value.find((p) => p.title.toLowerCase() === said)?.path ?? folders.value.find((f) => f.toLowerCase() === said))
    if (match) under.value = match
  } catch {
    // The page can still be made; the list only helps choosing the place.
  }
})

const path = computed(() => {
  const name = title.value.trim().replace(/\//g, '-')
  return under.value ? `${under.value}/${name}` : name
})

const escaped = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
const html = () =>
  text.value.trim().split(/\n{2,}/).filter(Boolean).map((p) => `<p>${escaped(p).replace(/\n/g, '<br>')}</p>`).join('')

async function save() {
  if (!title.value.trim() || state.value === 'saving') return
  state.value = 'saving'
  try {
    await api.post('/portal/wiki/page', { path: path.value, title: title.value.trim(), content: html(), base_revision: 0 })
    state.value = 'saved'
    emit('saved')
  } catch (e) {
    state.value = e instanceof ApiError && e.status === 409 ? 'exists' : 'failed'
  }
}
</script>

<template>
  <div class="wiki-card">
    <template v-if="state === 'saved'">
      <p role="status">{{ t('wikiCard.saved') }}</p>
      <router-link :to="{ name: 'portal-wiki', params: { pathMatch: path.split('/') } }"><bdi>{{ title }}</bdi></router-link>
    </template>
    <form v-else @submit.prevent="save">
      <p class="note">{{ t('wikiCard.new') }}</p>
      <input v-model="title" type="text" dir="auto" maxlength="100" :aria-label="t('wikiCard.title')" :placeholder="t('wikiCard.title')" />
      <label>
        {{ t('wikiCard.under') }}
        <select v-model="under">
          <option value="">{{ t('wikiCard.top') }}</option>
          <option v-for="p in places" :key="p" :value="p">{{ p }}</option>
        </select>
      </label>
      <textarea v-model="text" rows="6" dir="auto" :aria-label="t('wikiCard.text')" :placeholder="t('wikiCard.text')"></textarea>
      <p class="note">{{ t('wikiCard.everyone') }}</p>
      <p v-if="state === 'exists'" role="alert" class="error-message">{{ t('wikiCard.exists') }}</p>
      <p v-else-if="state === 'failed'" role="alert" class="error-message">{{ t('wikiCard.failed') }}</p>
      <div class="buttons">
        <button type="submit" :disabled="!title.trim() || state === 'saving'">{{ t('common.create') }}</button>
        <button type="button" class="secondary" @click="emit('cancel')">{{ t('common.cancel') }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.wiki-card form {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.wiki-card textarea {
  width: 100%;
  box-sizing: border-box;
}
.buttons {
  display: flex;
  gap: 0.5rem;
}
</style>
