<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useScopedQuery } from '@stuhelper/vue-core'
import { useActiveSchool } from './api'
import NotFoundView from '../home/NotFoundView.vue'

const route = useRoute()
const router = useRouter()
const { school } = useActiveSchool()
const address = computed(() => String(route.params.address))
const resolved = useScopedQuery('public-address', async (api) => {
  if (!school.value) return null
  const path = { school: school.value.slug, address: address.value }
  if (route.path.startsWith('/profiles/')) {
    const { data } = await api().GET('/api/v1/schools/{school}/profiles/{address}', { params: { path } })
    return '/@' + encodeURIComponent(data!.username)
  }
  const kind = route.path.startsWith('/courses/') ? 'course' : route.path.startsWith('/teachers/') ? 'teacher' : 'resource'
  const namespace = route.path.includes('/id/') || kind === 'resource' ? 'reference' : 'address'
  const { data } = await api().GET('/api/v1/schools/{school}/catalog/addresses/{kind}/{namespace}/{address}', {
    params: { path: { ...path, kind, namespace } },
  })
  return '/' + kind + 's/' + data!.short_code
}, () => [school.value?.slug, route.path])
watch(resolved.data, (path) => {
  if (path) void router.replace({ path, query: { school: school.value?.slug } })
}, { immediate: true })
</script>
<template>
  <NotFoundView v-if="resolved.error.value || (!school && !resolved.isPending.value)" />
</template>
