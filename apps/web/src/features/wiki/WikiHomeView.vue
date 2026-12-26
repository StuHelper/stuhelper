<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebouncedValue } from '@stuhelper/vue-core'
import PageHeader from '../../shared/ui/PageHeader.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import WikiLayout from './WikiLayout.vue'
import WikiEntries from './WikiEntries.vue'
import { useDirectory } from './api'

const { t } = useI18n()
const directory = useDirectory()
const { school, current, sections, filters } = directory
const q = ref('')
watch(school, () => (q.value = ''), { flush: 'sync' })
const query = useDebouncedValue(() => q.value.trim(), { resetOn: () => school.value })
</script>

<template>
  <WikiLayout :directory="directory">
    <PageHeader :title="t('wiki.title')" :eyebrow="current?.name" />
    <SearchField v-model="q" :aria-label="t('wiki.search')" :placeholder="t('wiki.search')" maxlength="150" />
    <WikiEntries :school="school" :sections="sections" :filters="filters" :query="query" />
  </WikiLayout>
</template>
