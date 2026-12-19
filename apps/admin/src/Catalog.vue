<script setup lang="ts">
import { Empty, Skeleton } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useSchoolScope } from '@stuhelper/vue-core'
import { useStructure } from './catalog'
import CatalogAlert from './CatalogAlert.vue'
import CatalogList from './CatalogList.vue'
const { t } = useI18n()
const school = useSchoolScope()
const { data, error, refetch } = useStructure()
</script>
<template>
  <Empty v-if="!school" :description="t('catalog.chooseSchool')" />
  <CatalogAlert v-else-if="error" :error="error" read @reload="refetch()" />
  <CatalogList v-else-if="data" :key="data.id" :structure="data" />
  <Skeleton v-else active />
</template>
