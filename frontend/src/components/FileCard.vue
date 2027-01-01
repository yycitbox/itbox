<script setup lang="ts">
// A file the assistant found for this person. Download and Ask go through the
// Files routes, which check their access again.
import { computed } from 'vue'
import { t } from '../i18n'
import { usePortalStore } from '../stores/portal'
import Icon from './Icon.vue'

export interface FoundFile { path: string; name?: string; size?: number; modified?: string }

const props = defineProps<{ file: FoundFile }>()
const portal = usePortalStore()

const name = computed(() => props.file.name ?? props.file.path.split('/').pop()!)
const folder = computed(() => {
  const parts = props.file.path.split('/').slice(0, -1)
  if (parts[0] && parts[0] === portal.username) parts[0] = t('assistant.myFiles')
  return parts.join(' › ')
})
const size = computed(() => {
  const n = props.file.size
  if (!n) return ''
  return n < 1024 * 1024 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / 1024 / 1024).toFixed(1)} MB`
})
const day = computed(() => (props.file.modified ? new Date(props.file.modified).toLocaleDateString() : ''))
const readable = computed(() => /\.(pdf|docx|txt|md)$/i.test(name.value))
</script>

<template>
  <div class="file-card">
    <Icon name="file" :size="20" />
    <div class="what">
      <strong><bdi>{{ name }}</bdi></strong>
      <span class="note"><bdi>{{ [folder, size, day].filter(Boolean).join(' · ') }}</bdi></span>
    </div>
    <a class="button secondary small" :href="`/api/portal/files/download?path=${encodeURIComponent(file.path)}`" download>{{ t('common.download') }}</a>
    <router-link v-if="readable" class="button secondary small" :to="{ name: 'portal-assistant', query: { file: file.path } }">{{ t('files.ask') }}</router-link>
  </div>
</template>

<style scoped>
.file-card {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 0.75rem;
  padding: 0.6rem 0.75rem;
  margin-block: 0.4rem;
  border: 1px solid var(--border);
  border-radius: 0.6rem;
}
.what {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 10rem;
  overflow-wrap: anywhere;
}
</style>
