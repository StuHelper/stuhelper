<script setup lang="ts">
import type { Branch } from './api'
import { wikiPath } from './paths'

defineProps<{ branches: Branch[]; school: string; current?: string }>()
</script>

<template>
  <ul>
    <li v-for="{ page, children } in branches" :key="page.id">
      <RouterLink
        :to="wikiPath(school, page.short_code, page.slug)"
        :aria-current="current === page.short_code ? 'page' : undefined"
      >{{ page.title }}</RouterLink>
      <WikiTreeNav v-if="children.length" :branches="children" :school="school" :current="current" />
    </li>
  </ul>
</template>

<style scoped>
li ul { margin-inline-start: .65rem; padding-inline-start: .5rem; border-inline-start: 1px solid var(--separator); }
a { display: block; padding: .45rem .55rem; font-size: .9375rem; color: var(--label); border-radius: var(--radius-sm); overflow-wrap: anywhere; }
a:hover { background: var(--fill); text-decoration: none; }
a[aria-current="page"] { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
</style>
