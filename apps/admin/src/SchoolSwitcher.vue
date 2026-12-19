<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AutoComplete } from 'ant-design-vue'
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import { useAdminSchools } from './catalog'

const { t } = useI18n()
const { principal } = useRuntime()
const route = useRoute()
const school = useSchoolScope()
const input = ref(school.value)
const { data, refetch } = useAdminSchools()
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
  [data, () => route.meta.permission, school],
  () => {
    if (route.meta.permission === 'catalog.read' && !school.value && data.value?.length)
      school.value = data.value[0].slug
  },
  { immediate: true },
)
function filterSchool(term: string, option?: { label?: unknown }) {
  if (term === school.value && options.value.some((item) => item.value === term)) return true
  return String(option?.label).toLowerCase().includes(term.toLowerCase())
}
const canClear = computed(
  () =>
    !!principal.value?.is_super_admin ||
    !!principal.value?.grants.some(
      (g) => g.permission === route.meta.permission && g.school === '*',
    ),
)
watch(school, (value) => {
  input.value = value
})
function apply(value: unknown) {
  const code = typeof value === 'string' ? value.trim() : ''
  if (!code && !canClear.value) {
    input.value = school.value
    return
  }
  school.value = code
  input.value = code === '*' ? '' : code
}
</script>
<template>
  <form
    class="school"
    data-testid="school"
    :title="options.find((item) => item.value === school)?.label ?? t('shell.switch')"
    @submit.prevent="apply(input)"
  >
    <label for="school-code" class="visually-hidden">{{ t('scope.school') }}</label>
    <AutoComplete
      id="school-code"
      v-model:value="input"
      size="small"
      :allow-clear="canClear && route.meta.permission !== 'catalog.read'"
      :filter-option="filterSchool"
      :default-active-first-option="false"
      :options="options"
      :placeholder="t('scope.global')"
      @blur="input = school"
      @dropdown-visible-change="(open: boolean) => open && !data && refetch()"
      @select="apply"
      @clear="apply('')"
    />
  </form>
</template>
