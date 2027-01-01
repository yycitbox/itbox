<script setup lang="ts">
// The writing box of a message: words with bold, lists and links.
import { onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import { Editor, EditorContent } from '@tiptap/vue-3'
import StarterKit from '@tiptap/starter-kit'
import Link from '@tiptap/extension-link'
import { t } from '../../i18n'

const props = defineProps<{ modelValue: string; label: string }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()

const editor = shallowRef<Editor>()
// Spaces are kept as written.
const parse = { preserveWhitespace: 'full' as const }

onMounted(() => {
  editor.value = new Editor({
    content: props.modelValue,
    parseOptions: parse,
    extensions: [
      StarterKit.configure({ heading: false, code: false, codeBlock: false, horizontalRule: false, strike: false }),
      Link.configure({ openOnClick: false }),
    ],
    editorProps: { attributes: { role: 'textbox', 'aria-multiline': 'true', 'aria-label': props.label, dir: 'auto' } },
    onUpdate: ({ editor }) => emit('update:modelValue', editor.isEmpty ? '' : editor.getHTML()),
  })
})
onBeforeUnmount(() => editor.value?.destroy())
// Text put here from outside, such as the AI's.
watch(
  () => props.modelValue,
  (html) => {
    const e = editor.value
    if (e && html !== (e.isEmpty ? '' : e.getHTML())) e.commands.setContent(html, false, parse)
  },
)

function link() {
  const e = editor.value
  if (!e) return
  const url = window.prompt(t('wikiTools.linkUrl'), (e.getAttributes('link').href as string | undefined) ?? 'https://')
  if (url === null) return
  const chain = e.chain().focus().extendMarkRange('link')
  if (!url || url === 'https://') chain.unsetLink().run()
  else if (e.state.selection.empty && !e.isActive('link')) e.chain().focus().insertContent({ type: 'text', text: url, marks: [{ type: 'link', attrs: { href: url } }] }).run()
  else chain.setLink({ href: url }).run()
}

const buttons = [
  { name: 'bold', face: 'B', on: () => editor.value?.chain().focus().toggleBold().run() },
  { name: 'italic', face: 'I', on: () => editor.value?.chain().focus().toggleItalic().run() },
  { name: 'bulletList', face: '•', on: () => editor.value?.chain().focus().toggleBulletList().run(), label: 'bullets' },
  { name: 'orderedList', face: '1.', on: () => editor.value?.chain().focus().toggleOrderedList().run(), label: 'numbers' },
  { name: 'link', face: '🔗', on: link },
]
</script>

<template>
  <div class="rich">
    <!-- mousedown.prevent keeps the selection in the text while a button is used. -->
    <div class="tools" @mousedown.prevent>
      <button v-for="b in buttons" :key="b.name" type="button" class="secondary" :class="[b.name, { on: editor?.isActive(b.name) }]" :aria-pressed="!!editor?.isActive(b.name)" :aria-label="t(`mail.${b.label ?? b.name}`)" :title="t(`mail.${b.label ?? b.name}`)" @click="b.on">{{ b.face }}</button>
    </div>
    <EditorContent :editor="editor" class="words" />
  </div>
</template>

<style scoped>
.rich { border: 1px solid var(--border); border-radius: 8px; overflow: hidden; }
.tools { display: flex; gap: 2px; padding: 0.25rem; border-bottom: 1px solid var(--border); }
.tools button { min-width: 2rem; min-height: 1.9rem; padding: 0.2rem 0.5rem; font-size: 0.85rem; border-color: transparent; background: transparent; }
.tools button.on { background: var(--accent-soft); border-color: var(--accent); }
.tools .bold { font-weight: 800; }
.tools .italic { font-style: italic; }
.words { max-height: 26rem; overflow-y: auto; }
.words :deep(.ProseMirror) { min-height: 12rem; padding: 0.6rem 0.75rem; outline-offset: -2px; white-space: pre-wrap; overflow-wrap: anywhere; color: var(--text); }
.words :deep(p) { margin: 0; min-height: 1.4em; }
.words :deep(ul), .words :deep(ol) { margin: 0.25rem 0; padding-inline-start: 1.5rem; }
.words :deep(blockquote) { margin: 0.25rem 0; padding-inline-start: 0.75rem; border-inline-start: 3px solid var(--border); }
</style>
