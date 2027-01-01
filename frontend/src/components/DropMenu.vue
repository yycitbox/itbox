<script setup lang="ts">
// A button that opens a short list of actions. Choosing one, pressing Escape or
// clicking elsewhere closes it.
import { onBeforeUnmount, ref, watch } from 'vue'
import Icon from './Icon.vue'

defineProps<{ label: string; icon?: string; iconOnly?: boolean; up?: boolean; start?: boolean }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const button = ref<HTMLButtonElement | null>(null)

const outside = (e: Event) => {
  if (!root.value?.contains(e.target as Node)) open.value = false
}
watch(open, (now) => (now ? document.addEventListener('pointerdown', outside) : document.removeEventListener('pointerdown', outside)))
onBeforeUnmount(() => document.removeEventListener('pointerdown', outside))

function escape() {
  if (!open.value) return
  open.value = false
  button.value?.focus()
}
function chosen(e: Event) {
  if ((e.target as HTMLElement).closest('button')) open.value = false
}
</script>

<template>
  <div ref="root" class="drop" @keydown.escape="escape">
    <button ref="button" type="button" class="secondary" :class="{ bare: iconOnly }" :aria-expanded="open" :aria-label="iconOnly ? label : undefined" :title="iconOnly ? label : undefined" @click="open = !open">
      <Icon v-if="icon" :name="icon" :size="16" />
      <template v-if="!iconOnly">{{ label }} <span class="caret" aria-hidden="true">▾</span></template>
    </button>
    <div v-if="open" class="panel" :class="{ up, start }" @click="chosen">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.drop { position: relative; display: inline-flex; }
.drop > button { display: inline-flex; align-items: center; gap: 0.35rem; }
.drop > button.bare { padding-inline: 0.6rem; }
.caret { font-size: 0.7em; opacity: 0.7; }
.panel {
  position: absolute; top: calc(100% + 4px); inset-inline-end: 0; z-index: 20;
  min-width: 13rem; max-height: 18rem; overflow-y: auto; padding: 0.3rem;
  display: flex; flex-direction: column;
  background: var(--surface); border: 1px solid var(--border); border-radius: 10px;
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.18);
}
.panel.start { inset-inline-end: auto; inset-inline-start: 0; }
.panel.up { top: auto; bottom: calc(100% + 4px); }
.panel :deep(button) {
  background: none; border: 0; box-shadow: none; color: var(--text); font-weight: 500;
  text-align: start; width: 100%; border-radius: 6px; padding: 0.45rem 0.6rem;
}
.panel :deep(button:hover:not(:disabled)) { background: var(--surface-hover); }
.panel :deep(p) { margin: 0; padding: 0.4rem 0.6rem; font-size: 0.8rem; color: var(--text-dim); }
.panel :deep(hr) { width: 100%; border: 0; border-top: 1px solid var(--border); margin: 0.25rem 0; }
</style>
