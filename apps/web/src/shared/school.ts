import { computed, shallowRef, watch, type Ref, type ShallowRef } from 'vue'
import { useRuntime, useScopedQuery, readStorage, writeStorage } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import { useVisibleContent } from './composables/visibleContent'
import { useProfile } from '../features/account/api'

export type Schema = components['schemas']
const knownSchoolsByClient = new WeakMap<object, ShallowRef<Schema['SchoolSummary'][]>>()
function schoolStore(client: object) {
  let store = knownSchoolsByClient.get(client)
  if (!store) {
    store = shallowRef<Schema['SchoolSummary'][]>([])
    knownSchoolsByClient.set(client, store)
  }
  return store
}
export function useKnownSchools() {
  return schoolStore(useRuntime().client)
}
export function useSchools() {
  const store = schoolStore(useRuntime().client)
  return useScopedQuery(
    'schools',
    async (api) => {
      const list = (await api().GET('/api/v1/schools')).data!
      store.value = list
      return list
    },
    undefined,
    { publicDirectory: true, retryOnMount: false },
  )
}

export function useActiveSchool() {
  const { activeSchool, school: scope, sessionEpoch, principal, http } = useRuntime()
  const schools = useSchools()
  const profile = useProfile()
  const available = useVisibleContent(schools)
  const storageKey = 'stuhelper.school'
  // A scoped denial purges the profile and school queries at different times.
  // Keep only the selected public school during that gap, never a previous user's preference.
  type Selection = {
    epoch: number
    signal: AbortSignal
    user?: string
    scope: string
    school?: Schema['SchoolSummary']
  }
  const selected = computed<Selection>((previous) => {
    const key = {
      epoch: sessionEpoch.value,
      signal: http.binarySignal,
      user: principal.value?.id,
      scope: scope.value,
    }
    const last =
      previous?.epoch === key.epoch && previous.signal === key.signal &&
      previous.user === key.user && previous.scope === key.scope
        ? previous.school
        : undefined
    const options = available.value
    if (options === undefined) return { ...key, school: last }
    const find = (slug?: string | null) =>
      options?.find((s) => s.slug === slug?.trim().toLowerCase())
    const requested = find(key.scope)
    if (requested) return { ...key, school: requested }
    if (profile.isPending.value) return { ...key, school: find(last?.slug) }
    if (!profile.data.value && last) return { ...key, school: find(last.slug) }
    const school = find(profile.data.value?.preferred_school) ?? find(readStorage(storageKey)) ?? options?.[0]
    return { ...key, school }
  })
  const school = computed(() => selected.value.school)
  watch(
    school,
    (value) => {
      if (value) {
        activeSchool.value = value.slug
        writeStorage(storageKey, value.slug)
      }
    },
    { immediate: true },
  )
  return { school, schools, profile }
}

export function useStructure(slug: Ref<string | undefined>) {
  return useScopedQuery(
    'structure',
    async (api) => {
      if (!slug.value) return null
      return (
        await api().GET('/api/v1/schools/{school}', { params: { path: { school: slug.value } } })
      ).data!
    },
    () => slug.value,
  )
}
