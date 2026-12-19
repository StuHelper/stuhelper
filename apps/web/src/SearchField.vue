<script setup lang="ts">
import { Search } from 'lucide-vue-next'
defineProps<{ label: string; placeholder: string }>()
const text = defineModel<string>({ required: true })
</script>
<template>
  <label class="search-field">
    <Search aria-hidden="true" />
    <input
      v-model="text"
      type="search"
      maxlength="128"
      class="input"
      :placeholder="placeholder"
      :aria-label="label"
    />
  </label>
</template>
