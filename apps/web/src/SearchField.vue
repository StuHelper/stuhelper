<script setup lang="ts">
import { Search, X } from 'lucide-vue-next'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

defineProps<{ label: string; placeholder: string }>()
const text = defineModel<string>({ required: true })
const { t } = useI18n()
const input = ref<HTMLInputElement>()
function clear() {
  text.value = ''
  input.value?.focus()
}
function escape(event: KeyboardEvent) {
  if (!text.value) return
  clear()
  event.stopPropagation()
}
</script>
<template>
  <div class="d-search">
    <Search aria-hidden="true" />
    <input
      ref="input"
      v-model="text"
      type="search"
      maxlength="128"
      :placeholder="placeholder"
      :aria-label="label"
      @keydown.esc="escape"
    />
    <button
      v-if="text"
      class="d-search-clear"
      type="button"
      :aria-label="t('catalog.clearSearch')"
      @click="clear"
    >
      <X aria-hidden="true" />
    </button>
  </div>
</template>
