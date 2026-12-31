<script setup lang="ts">
// An answer as written by the model: paragraphs, lists and bold. It is text
// from a model that read other people's files, so it is never put in as HTML.
import { computed } from 'vue'

const props = defineProps<{ text: string }>()

// A step keeps the number it was written with: a gap or a note under it starts
// a new list, which would otherwise count from 1 again.
interface Block { kind: 'p' | 'ul' | 'ol'; lines: { text: string; value?: string }[] }
const blocks = computed(() => {
  const all: Block[] = []
  let open = false
  for (const line of props.text.split('\n')) {
    const item = line.match(/^\s*(?:([-*•])|(\d+)[.)])\s+(.*)$/)
    const kind = item ? (item[2] ? 'ol' : 'ul') : 'p'
    const words = item ? item[3] : line.replace(/^#{1,6}\s+(.*)$/, '**$1**')
    if (!words.trim()) {
      open = false
      continue
    }
    const last = all[all.length - 1]
    const said = { text: words, value: item?.[2] }
    if (open && last.kind === kind) last.lines.push(said)
    else all.push({ kind, lines: [said] })
    open = true
  }
  return all
})

// Bold words, and the marks that point at what was checked.
const parts = (line: string) =>
  line
    .split(/(\*\*[^*]+\*\*|\[\d[\d, ]*\])/)
    .filter(Boolean)
    .map((s) => (s.startsWith('**') && s.endsWith('**') && s.length > 4 ? { bold: true, text: s.slice(2, -2) } : { cite: /^\[\d[\d, ]*\]$/.test(s), text: s }))
</script>

<template>
  <div class="answer" dir="auto">
    <template v-for="(b, i) in blocks" :key="i">
      <p v-if="b.kind === 'p'">
        <template v-for="(line, n) in b.lines" :key="n"><br v-if="n" /><template v-for="(part, k) in parts(line.text)" :key="k"><strong v-if="part.bold">{{ part.text }}</strong><span v-else-if="part.cite" class="cite">{{ part.text }}</span><template v-else>{{ part.text }}</template></template></template>
      </p>
      <component :is="b.kind" v-else>
        <li v-for="(line, n) in b.lines" :key="n" :value="line.value"><template v-for="(part, k) in parts(line.text)" :key="k"><strong v-if="part.bold">{{ part.text }}</strong><span v-else-if="part.cite" class="cite">{{ part.text }}</span><template v-else>{{ part.text }}</template></template></li>
      </component>
    </template>
  </div>
</template>

<style scoped>
.answer {
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.answer > * {
  margin: 0 0 0.6rem;
}
.answer > :last-child {
  margin-bottom: 0;
}
ul,
ol {
  padding-inline-start: 1.4rem;
}
.cite {
  color: var(--text-dim);
  font-size: 0.8em;
}
</style>
