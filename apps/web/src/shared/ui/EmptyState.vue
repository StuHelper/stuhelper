<script setup lang="ts">
import { Inbox, SearchX } from 'lucide-vue-next'
import type { Component } from 'vue'

// An empty list says what is missing, with a symbol, and may offer the next step in its slot.
// "search" is for a filter or search that matched nothing; "inbox" for a list that has no rows yet.
// `heading` renders the text as a level-2 heading, for a page or panel whose whole content is this state.
withDefaults(defineProps<{ text: string; hint?: string; tone?: 'inbox' | 'search'; icon?: Component; heading?: boolean }>(), { hint: '', tone: 'inbox', icon: undefined, heading: false })
</script>

<template>
  <div class="empty-state">
    <span
      class="empty-state-icon"
      aria-hidden="true"
    ><component :is="icon ?? (tone === 'search' ? SearchX : Inbox)" /></span>
    <component
      :is="heading ? 'h2' : 'p'"
      class="empty"
    >
      {{ text }}
    </component>
    <p
      v-if="hint"
      class="empty-state-hint"
    >
      {{ hint }}
    </p>
    <slot />
  </div>
</template>
