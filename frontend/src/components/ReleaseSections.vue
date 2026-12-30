<script setup lang="ts">
defineProps<{ sections: { title: string; items: string[] }[] }>()
</script>

<!-- The notes are written in English, also inside a right-to-left panel. -->
<template>
  <div dir="ltr">
    <template v-for="section in sections" :key="section.title">
      <h4>{{ section.title }}</h4>
      <ul>
        <li v-for="item in section.items" :key="item">{{ item }}</li>
      </ul>
    </template>
  </div>
</template>

<style scoped>
h4 {
  margin: 0.6rem 0 0.2rem;
  font-size: 0.85rem;
}
ul {
  margin: 0;
  padding-left: 1.2rem;
  color: var(--text-dim);
}
</style>
