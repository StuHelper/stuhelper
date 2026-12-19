<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useSchoolScope } from '@stuhelper/vue-core'
import type { Schema } from './catalog'

defineProps<{ school: Schema['School']; options: Schema['School'][] }>()
const { t } = useI18n()
const scope = useSchoolScope()
</script>
<template>
  <select
    class="select mini school-picker"
    :value="school.slug"
    :aria-label="t('catalog.school')"
    @change="scope = ($event.target as HTMLSelectElement).value"
  >
    <option v-for="item in options" :key="item.slug" :value="item.slug">{{ item.name }}</option>
  </select>
</template>
