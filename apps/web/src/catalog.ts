import { computed, watch } from 'vue'
import { useScopedQuery, useSchoolScope } from '@stuhelper/vue-core'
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
  let saved: string | null = null
  try {
    saved = localStorage.getItem(storageKey)
  } catch {
    // Private browsing can disable storage.
  }
  const school = computed(() => {
    const options = schools.data.value ?? []
    const find = (slug?: string | null) =>
      options.find((s) => s.slug === slug?.trim().toLowerCase())
    const requested = find(scope.value)
    if (requested || profile.isPending.value) return requested
    return find(profile.data.value?.preferred_school) ?? find(saved) ?? options[0]
  })
  watch(
    school,
    (value) => {
      if (!value) return
      saved = value.slug
      try {
        localStorage.setItem(storageKey, value.slug)
      } catch {
        // The URL still works without storage.
      }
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
