<script setup lang="ts">
import { formatDate, formatDateTime, formatSize, t } from '../i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { errorText } from '../api/client'
import { useAntivirusStore, type AntivirusEvent, type QuarantinedFile } from '../stores/antivirus'
import { useModulesStore } from '../stores/modules'

const antivirus = useAntivirusStore()
const modules = useModulesStore()

const ready = computed(() => modules.statuses['antivirus']?.status === 'running')
const loading = ref(true)
const loadError = ref('')
const error = ref('')
const notice = ref('')
const busy = ref(0)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    await modules.fetchAll()
    if (ready.value) await antivirus.fetchAll()
  } catch (e) {
    loadError.value = errorText(e, t('antivirus.loadFailed'))
  } finally {
    loading.value = false
  }
}

let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  load()
  timer = setInterval(() => { if (ready.value && !busy.value) antivirus.fetchAll().catch(() => undefined) }, 30000)
})
onBeforeUnmount(() => clearInterval(timer))

// The engine names no date until it has loaded its definitions.
const definitions = computed(() => {
  const at = antivirus.status.definitions
  return at && !at.startsWith('0001') ? formatDate(at) : ''
})

const KINDS: Record<string, string> = {
  infected: 'antivirus.kindInfected', restored: 'antivirus.kindRestored', deleted: 'antivirus.kindDeleted',
  skipped: 'antivirus.kindSkipped', engine_down: 'antivirus.kindEngineDown', engine_up: 'antivirus.kindEngineUp',
  definitions_old: 'antivirus.kindDefinitionsOld',
}
const kind = (e: AntivirusEvent) => (KINDS[e.kind] ? t(KINDS[e.kind]) : e.kind)

async function act(item: QuarantinedFile, question: string, run: (id: number) => Promise<unknown>) {
  if (!window.confirm(t(question, { path: item.path }))) return
  busy.value = item.id
  error.value = ''
  notice.value = ''
  try {
    await run(item.id)
    await antivirus.fetchAll()
  } catch (e) {
    error.value = errorText(e, t('antivirus.actionFailed'))
  } finally {
    busy.value = 0
  }
}
const restore = (item: QuarantinedFile) => act(item, 'antivirus.restoreConfirm', async (id) => {
  const res = await antivirus.restore(id)
  if (res?.path && res.path !== item.path) notice.value = t('antivirus.restoredAs', { path: res.path })
})
const remove = (item: QuarantinedFile) => act(item, 'antivirus.deleteConfirm', antivirus.remove)
</script>

<template>
  <div>
    <h1>{{ t('antivirus.title') }}</h1>
    <p class="subtitle">{{ t('antivirus.lead') }}</p>

    <p v-if="loading" class="hint">{{ t('common.loading') }}</p>
    <div v-else-if="!ready" class="notice">
      {{ t('antivirus.notRunning') }} <router-link to="/modules">{{ t('mesh.store') }}</router-link>.
    </div>
    <div v-else-if="loadError" class="notice">{{ loadError }} <button class="secondary" @click="load">{{ t('common.retry') }}</button></div>

    <template v-else>
      <div class="summary">
        <span class="pill" :class="antivirus.status.state === 'working' ? 'pill-good' : 'pill-warn'">
          {{ antivirus.status.state === 'working' ? t('antivirus.working') : antivirus.status.state === 'starting' ? t('antivirus.starting') : t('antivirus.down') }}
        </span>
        <span v-if="definitions" class="pill pill-neutral">{{ t('antivirus.definitions', { date: definitions }) }}</span>
      </div>
      <p v-if="antivirus.status.state === 'down'" class="notice bad">{{ t('antivirus.downHint') }}</p>
      <p v-else-if="antivirus.status.state === 'starting'" class="hint">{{ t('antivirus.startingHint') }}</p>

      <h2>{{ t('antivirus.quarantine') }}</h2>
      <p class="hint">{{ t('antivirus.quarantineHint') }}</p>
      <p v-if="error" class="error-message">{{ error }}</p>
      <p v-if="notice" role="status" class="notice">{{ notice }}</p>
      <div v-if="!antivirus.items.length" class="card empty">{{ t('antivirus.quarantineEmpty') }}</div>
      <div v-else class="table-wrap card">
        <table>
          <thead>
            <tr>
              <th>{{ t('antivirus.file') }}</th>
              <th>{{ t('antivirus.virus') }}</th>
              <th>{{ t('antivirus.when') }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in antivirus.items" :key="item.id">
              <td>
                <bdi dir="ltr" class="path">{{ item.path }}</bdi>
                <div class="sub">{{ formatSize(item.size) }}<template v-if="item.user"> · {{ item.user }}</template></div>
              </td>
              <td><bdi dir="ltr">{{ item.threat }}</bdi></td>
              <td>{{ formatDateTime(item.at) }}</td>
              <td class="act">
                <button type="button" class="small secondary" :disabled="!!busy" @click="restore(item)">{{ t('antivirus.restore') }}</button>
                <button type="button" class="small danger" :disabled="!!busy" @click="remove(item)">{{ t('common.delete') }}</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <h2>{{ t('antivirus.activity') }}</h2>
      <div v-if="!antivirus.events.length" class="card empty">{{ t('antivirus.activityEmpty') }}</div>
      <div v-else class="table-wrap card">
        <table>
          <tbody>
            <tr v-for="(e, i) in antivirus.events" :key="i">
              <td class="time">{{ formatDateTime(e.at) }}</td>
              <td>
                <strong>{{ kind(e) }}</strong>
                <bdi v-if="e.path" dir="ltr" class="path"> {{ e.path }}</bdi>
                <div v-if="e.threat || e.detail || e.user" class="sub">
                  <bdi dir="ltr">{{ [e.threat, e.detail, e.user].filter(Boolean).join(' · ') }}</bdi>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<style scoped>
h1 { margin-bottom: 0.35rem; }
h2 { font-size: 1.05rem; margin: 1.6rem 0 0.5rem; }
.subtitle { color: var(--text-dim); font-size: 0.92rem; margin: 0 0 1.25rem; }
.hint { font-size: 0.85rem; color: var(--text-dim); }
.notice {
  border: 1px solid var(--border);
  background: var(--surface);
  border-radius: 10px;
  padding: 0.8rem 1rem;
  max-width: 36rem;
  color: var(--text-dim);
  font-size: 0.9rem;
}
.notice.bad { border-color: var(--danger-text); color: var(--danger-text); }
.summary { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-bottom: 1rem; }
.empty { padding: 1.2rem; color: var(--text-dim); font-size: 0.92rem; }
.table-wrap { overflow-x: auto; padding: 0; }
table { border-collapse: collapse; width: 100%; }
th {
  text-align: start;
  padding: 0.6rem 0.8rem;
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--text-faint);
  border-bottom: 1px solid var(--border);
}
td { padding: 0.6rem 0.8rem; border-bottom: 1px solid var(--border); vertical-align: top; }
tbody tr:last-child td { border-bottom: 0; }
.path { overflow-wrap: anywhere; }
.sub { font-size: 0.78rem; color: var(--text-faint); }
.time { white-space: nowrap; color: var(--text-dim); font-size: 0.85rem; }
.act { text-align: end; white-space: nowrap; }
.act button + button { margin-inline-start: 0.4rem; }
</style>
