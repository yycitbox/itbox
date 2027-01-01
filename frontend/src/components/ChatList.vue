<script setup lang="ts">
import { computed, ref } from 'vue'
import { t } from '../i18n'
import type { Chat } from '../chats'
import Icon from './Icon.vue'

const props = defineProps<{ chats: Chat[]; current: number; more: boolean }>()
const emit = defineEmits<{ open: [id: number]; new: []; rename: [id: number, title: string]; remove: [id: number]; older: [] }>()

const groups = computed(() => {
  const midnight = new Date().setHours(0, 0, 0, 0)
  const today = props.chats.filter((c) => Date.parse(c.updated) >= midnight)
  const earlier = props.chats.filter((c) => !today.includes(c))
  return [
    { name: t('chats.today'), chats: today },
    { name: t('chats.earlier'), chats: earlier },
  ].filter((g) => g.chats.length)
})

// The chat whose "..." is open, and what is being done with it.
const menu = ref(0)
const doing = ref<'' | 'rename' | 'remove'>('')
const title = ref('')
function toggle(id: number) {
  menu.value = menu.value === id ? 0 : id
  doing.value = ''
}
function startRename(c: Chat) {
  title.value = c.title
  doing.value = 'rename'
}
function rename(id: number) {
  if (title.value.trim()) emit('rename', id, title.value.trim())
  menu.value = 0
}
function remove(id: number) {
  emit('remove', id)
  menu.value = 0
}
</script>

<template>
  <nav class="chat-list" :aria-label="t('chats.title')">
    <button type="button" class="secondary new" @click="emit('new')"><Icon name="plus" :size="16" /> {{ t('chats.new') }}</button>
    <slot />
    <template v-for="g in groups" :key="g.name">
      <h2>{{ g.name }}</h2>
      <ul>
        <li v-for="c in g.chats" :key="c.id">
          <div class="row" :class="{ current: c.id === current }">
            <button type="button" class="open" :aria-current="c.id === current || undefined" dir="auto" @click="emit('open', c.id)"><span v-if="c.unseen" class="new-answer" :title="t('jobs.newAnswer')" :aria-label="t('jobs.newAnswer')" role="img"></span>{{ c.title }}</button>
            <button type="button" class="more" :aria-expanded="menu === c.id" :aria-label="t('chats.options', { title: c.title })" @click="toggle(c.id)">⋯</button>
          </div>
          <div v-if="menu === c.id" class="menu">
            <form v-if="doing === 'rename'" @submit.prevent="rename(c.id)">
              <input v-model="title" maxlength="60" dir="auto" :aria-label="t('chats.name')" />
              <button type="submit">{{ t('chats.save') }}</button>
            </form>
            <template v-else-if="doing === 'remove'">
              <p>{{ t('chats.sure') }}</p>
              <button type="button" class="confirm" @click="remove(c.id)">{{ t('chats.delete') }}</button>
              <button type="button" class="secondary" @click="menu = 0">{{ t('chats.cancel') }}</button>
            </template>
            <template v-else>
              <button type="button" class="secondary" @click="startRename(c)"><Icon name="edit" :size="14" /> {{ t('chats.rename') }}</button>
              <button type="button" class="secondary" @click="doing = 'remove'"><Icon name="trash" :size="14" /> {{ t('chats.delete') }}</button>
            </template>
          </div>
        </li>
      </ul>
    </template>
    <button v-if="more" type="button" class="secondary older" @click="emit('older')">{{ t('chats.older') }}</button>
  </nav>
</template>

<style scoped>
.chat-list {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-height: 0;
  overflow-y: auto;
}
.new {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  padding: 0.6rem;
  border-radius: 10px;
}
.row .open {
  padding: 0.55rem 0.7rem;
}
/* The "..." shows where it is wanted, and always where there is no mouse. */
@media (hover: hover) {
  .row .more {
    opacity: 0;
  }
  .row:hover .more,
  .row.current .more,
  .row .more:focus-visible,
  .row .more[aria-expanded='true'] {
    opacity: 1;
  }
}
.menu button {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.8rem;
}
h2 {
  margin: 0.75rem 0 0.15rem;
  font-size: 0.75rem;
  text-transform: uppercase;
  color: var(--text-dim);
}
ul {
  list-style: none;
  margin: 0;
  padding: 0;
}
.row {
  display: flex;
  border-radius: 8px;
}
.row:hover {
  background: var(--surface-hover);
}
.row.current {
  background: var(--accent-soft);
}
.row button {
  background: transparent;
  border: 0;
  box-shadow: none;
  color: var(--text);
}
.open {
  flex: 1;
  min-width: 0;
  justify-content: flex-start;
  text-align: start;
  font-weight: 400;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  display: block;
}
.new-answer {
  display: inline-block;
  width: 0.5rem;
  height: 0.5rem;
  margin-inline-end: 0.35rem;
  border-radius: 50%;
  background: var(--accent);
}
.current .open {
  font-weight: 600;
}
.row .more {
  color: var(--text-dim);
  padding-inline: 0.5rem;
}
.menu,
.menu form {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  padding: 0.25rem 0;
}
.menu p {
  width: 100%;
  margin: 0;
}
.menu input {
  flex: 1;
  min-width: 0;
}
</style>
