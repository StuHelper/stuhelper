<script setup lang="ts">
import { Empty } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useSchoolScope } from '@stuhelper/vue-core'
import { useStructure } from './api'
import CampusPending from './CampusPending.vue'

const { t } = useI18n()
const school = useSchoolScope()
const { data, error, refetch } = useStructure()
</script>
<template>
  <Empty v-if="!school" :description="t('catalog.chooseSchool')" />
  <CampusPending v-else-if="error || !data" :error="error" @retry="refetch()" />
  <slot v-else :key="data.id" :structure="data"></slot>
</template>
