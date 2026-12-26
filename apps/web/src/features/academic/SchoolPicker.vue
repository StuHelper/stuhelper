<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppSelect from '../../shared/ui/AppSelect.vue'
import type { Schema } from './api'

defineProps<{ school: Schema['School']; options: Schema['School'][] }>()
const { t } = useI18n()
const router = useRouter()
const route = useRoute()
function change(school: string) {
  void router.replace({ query: { lang: route.query.lang, school } })
}
</script>
<template>
  <AppSelect
    class="select mini school-picker"
    :model-value="school.slug"
    :selected-label="school.name"
    :aria-label="t('catalog.school')"
    @update:model-value="change"
  >
    <option v-for="item in options" :key="item.slug" :value="item.slug">{{ item.name }}</option>
  </AppSelect>
</template>
<style scoped>
.school-picker.select { width: fit-content; max-inline-size: min(100%, 18rem); }
</style>
