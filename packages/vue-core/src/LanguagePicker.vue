<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { languageName } from '@stuhelper/i18n'
import { useRuntime } from './index'
const { t } = useI18n()
const { locale, locales } = useRuntime()
</script>
<template>
  <select v-model="locale" data-testid="language" :aria-label="t('common.language')">
    <option v-for="lang of locales" :key="lang" :value="lang">{{ languageName(lang) }}</option>
  </select>
</template>
<style scoped>
select {
  padding: 8px 12px;
  border: 1px solid var(--separator);
  border-radius: 10px;
  background: var(--surface-raised);
  color: var(--label);
  max-width: 48vw;
  font: inherit;
  cursor: pointer;
}
</style>
