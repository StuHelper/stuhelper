<script setup lang="ts">
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Alert } from 'ant-design-vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import { useWikiRouteCode } from './api'
import WikiStructure from './WikiStructure.vue'
const { t } = useI18n()
const school = useSchoolScope()
const routeCode = useWikiRouteCode()
const { sessionEpoch, denialEpoch } = useRuntime()
</script>
<template>
  <AdminPage :title="t('wiki.sections')">
    <Alert v-if="!school" type="info" :message="t('wiki.selectSchool')" />
    <WikiStructure v-else :key="[school, sessionEpoch, denialEpoch].join('/')" :school="school" :route-code="routeCode" />
  </AdminPage>
</template>
