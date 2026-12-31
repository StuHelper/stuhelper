<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AutoComplete } from 'ant-design-vue'
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import { useAdminSchools } from '../features/academic/api'

const { t } = useI18n()
const { principal, router } = useRuntime()
const route = useRoute()
const school = useSchoolScope()
const { data, refetch } = useAdminSchools()
const knownLabels = ref(new Map<string, string>())
watch(
  [() => principal.value?.id, () => JSON.stringify(principal.value?.grants ?? [])],
  () => {
    knownLabels.value = new Map()
  },
)
const options = computed(() => {
  const labels = new Map(data.value?.map((s) => [s.slug, s.name + ' (' + s.slug + ')']))
  for (const grant of principal.value?.grants ?? []) {
    if (
      grant.school !== '*' &&
      !labels.has(grant.school) &&
      grant.permission === route.meta.permission
    ) {
      labels.set(grant.school, grant.school)
    }
  }
  return [...labels].map(([value, label]) => ({ value, label }))
})
watch(
  data,
  (list) => {
    if (!list?.length) return
    const next = new Map(knownLabels.value)
    for (const s of list) next.set(s.slug, s.name + ' (' + s.slug + ')')
    knownLabels.value = next
  },
  { immediate: true },
)
const labelOf = (slug: string) =>
  options.value.find((item) => item.value === slug)?.label ?? knownLabels.value.get(slug) ?? slug
const slugOf = (raw: string) => {
  const option = options.value.find((item) => item.value === raw || item.label === raw)
  if (option) return option.value
  for (const [slug, label] of knownLabels.value.entries()) {
    if (slug === raw || label === raw) return slug
  }
  return raw
}
const input = ref(labelOf(school.value))
const focused = ref(false)
const hasGlobalSchool = computed(
  () =>
    !!principal.value?.is_super_admin ||
    !!principal.value?.grants.some(
      (g) => g.permission === route.meta.permission && g.school === '*',
    ),
)
const required = computed(() => {
  if (route.meta.requireSchool !== true) return false
  const globalModule = route.meta.globalModule
  if (typeof globalModule !== 'string') return true
  if (route.query.module === globalModule) return false
  return principal.value?.is_super_admin || principal.value?.grants.some(
    (g) => g.permission === route.meta.permission && g.module !== globalModule,
  )
})
const canClear = computed(() => {
  if (hasGlobalSchool.value) return !!route.meta.allSchools || !required.value
  if (!route.meta.allSchools) return false
  const schools = new Set(
    (principal.value?.grants ?? [])
      .filter((g) => g.permission === route.meta.permission && g.school && g.school !== '*')
      .map((g) => g.school),
  )
  return schools.size > 1
})
watch(
  [data, required, school, hasGlobalSchool],
  ([schools, needsSchool, selected, global]) => {
    // AdminShell already resolves school-limited grants, including unlisted schools.
    if (needsSchool && !selected && global && schools?.length) school.value = schools[0].slug
  },
  { immediate: true },
)
watch([school, options, knownLabels], () => {
  if (!focused.value) input.value = labelOf(school.value)
})
function filterSchool(term: string, option?: { label?: unknown }) {
  if (
    options.value.some(
      (item) => item.value === school.value && (term === item.label || term === item.value),
    )
  ) {
    return true
  }
  return String(option?.label).toLowerCase().includes(term.toLowerCase())
}
function onBlur() {
  focused.value = false
  input.value = labelOf(school.value)
}
async function apply(value: unknown) {
  const raw = typeof value === 'string' ? value.trim() : ''
  const code = slugOf(raw)
  if ((!code || code === '*') && !canClear.value) {
    input.value = labelOf(school.value)
    return
  }
  if (code === school.value) return
  await router.replace({
    query: { ...route.query, school: code && code !== '*' ? code : undefined,
      group_id: undefined, campus: undefined, selected: undefined },
    hash: route.hash,
  })
  input.value = labelOf(school.value)
}
</script>
<template>
  <form
    class="w-full min-w-0 sm:w-48"
    data-testid="school"
    :title="labelOf(school) || t('shell.switch')"
    @submit.prevent="apply(input)"
  >
    <label for="school-code" class="sr-only">{{ t('scope.school') }}</label>
    <AutoComplete
      id="school-code"
      class="w-full"
      v-model:value="input"
      size="small"
      :allow-clear="canClear"
      :filter-option="filterSchool"
      :default-active-first-option="false"
      :options="options"
      :placeholder="t('shell.schoolSwitcher.all')"
      @focus="focused = true"
      @blur="onBlur"
      @dropdown-visible-change="(open: boolean) => open && !data && refetch()"
      @select="apply"
      @clear="apply('')"
    />
  </form>
</template>
