import { computed, watch } from 'vue'
import { readStorage, useScopedQuery, useSchoolScope, writeStorage } from '@stuhelper/vue-core'
import type { components, paths } from '@stuhelper/client-core'

export type Schema = components['schemas']
export function useSchools() {
  return useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data!)
}

export function useActiveSchool() {
  const scope = useSchoolScope()
  const schools = useSchools()
  const profile = useScopedQuery(
    'profile',
    async (api) => (await api().GET('/api/v1/profile/me')).data!,
  )
  const storageKey = 'stuhelper.school'
  const school = computed(() => {
    const options = schools.data.value ?? []
    const find = (slug?: string | null) =>
      options.find((s) => s.slug === slug?.trim().toLowerCase())
    const requested = find(scope.value)
    if (requested || profile.isPending.value) return requested
    return find(profile.data.value?.preferred_school) ?? find(readStorage(storageKey)) ?? options[0]
  })
  watch(
    school,
    (value) => {
      if (value) writeStorage(storageKey, value.slug)
    },
    { immediate: true },
  )
  return { school, schools, scope }
}

export function hue(id: string) {
  let hash = 0
  for (const char of id) hash = (hash * 31 + char.charCodeAt(0)) % 360
  return 'hsl(' + hash + ' 65% 53%)'
}

export type CourseFilter = NonNullable<
  paths['/api/v1/schools/{school}/courses']['get']['parameters']['query']
>
