<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useRuntime, useSchoolScope, useScopedQuery } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Select } from 'ant-design-vue'
import { campusChoices } from '../scope'

const props = defineProps<{ campus?: string; module?: string; disabled?: boolean }>()
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { principal } = useRuntime()
const school = useSchoolScope()
const schools = useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data ?? [])
const options = computed(() => {
  const campuses = Array.isArray(schools.data.value)
    ? (schools.data.value.find((s) => s.slug === school.value)?.campuses ?? [])
    : []
  const { grants = [], is_super_admin } = principal.value ?? {}
  const choices = campusChoices(
    grants,
    String(route.meta.permission),
    school.value,
    props.module,
    typeof route.query.group_id === 'string' ? route.query.group_id : undefined,
  )
  const all = is_super_admin || choices.includes('*')
  const labels = new Map(campuses.map((c) => [c.slug, c.name]))
  const slugs = new Set(all ? labels.keys() : choices)
  if (props.campus) slugs.add(props.campus)
  return [
    ...(all ? [{ value: '*', label: t('catalog.allCampuses') }] : []),
    ...[...slugs].map((value) => ({ value, label: labels.get(value) || value })),
  ]
})
function change(value: unknown) {
  if (typeof value !== 'string' || !options.value.some((option) => option.value === value)) return
  void router.replace({
    query: { ...route.query, campus: value, selected: undefined, group_id: undefined },
  })
}
</script>
<template>
  <label v-if="school || campus" class="inline-flex min-w-0 flex-wrap items-center gap-2">
    {{ t('scope.campus') }}
    <Select
      :value="campus || '*'"
      :options="options"
      class="min-w-36"
      :aria-label="t('scope.campus')"
      :disabled="disabled || options.length < 2"
      @change="change"
    />
  </label>
</template>
