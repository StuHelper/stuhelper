<script setup lang="ts">
import { watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errorCode } from '@stuhelper/vue-core'
import { useActiveSchool } from '../../shared/school'
import AsyncState from '../../shared/ui/AsyncState.vue'
import { wikiPath } from './paths'

const { t } = useI18n()
const router = useRouter()
const { school, schools, profile } = useActiveSchool()
watch(school, (value) => {
  if (value) void router.replace(wikiPath(value.slug))
}, { immediate: true })
</script>

<template>
  <AsyncState
    :status="schools.error.value ? 'error' : schools.isPending.value || profile.isPending.value ? 'loading' : 'ready'"
    :error="errorCode(schools.error.value)"
    @retry="schools.refetch()"
  >
    <RouterLink v-if="!school" class="btn" to="/campus">{{ t('wiki.selectSchool') }}</RouterLink>
  </AsyncState>
</template>
