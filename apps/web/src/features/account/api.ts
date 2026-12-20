import { computed, reactive, ref, watch } from 'vue'
import type { components } from '@stuhelper/client-core'
import { errorKey, useRuntime, useScopedQuery, useScopedMutation } from '@stuhelper/vue-core'

export function useTerms() {
  return useScopedQuery('terms', async (api) => (await api().GET('/api/v1/auth/consents')).data!)
}

export function useConsent() {
  const { refreshSession } = useRuntime()
  const { data, error, refetch } = useTerms()
  const activeVersion = ref('')
  const checked = ref(false)
  watch(
    data,
    (terms) => {
      if (!terms?.version || terms.version === activeVersion.value) return
      activeVersion.value = terms.version
      checked.value = false
    },
    { immediate: true },
  )
  const accept = useScopedMutation<string>(async (http, version) => {
    try {
      await http.api().POST('/api/v1/auth/consents', { body: { document_key: 'terms', version } })
      await refreshSession()
    } catch (err) {
      if (errorKey(err) === 'error.conflict') await refetch()
      throw err
    }
  })
  function submit() {
    if (!checked.value || !activeVersion.value || accept.isPending.value) return
    accept.mutate(activeVersion.value)
  }
  return { activeVersion, checked, error, accept, submit, refetch }
}

export function usePublicProfile(username: () => string) {
  return useScopedQuery(
    'public-profile',
    async (api) =>
      (await api().GET('/api/v1/users/{username}', { params: { path: { username: username() } } }))
        .data!,
    username,
  )
}

export function useProfile() {
  return useScopedQuery('profile', async (api) => (await api().GET('/api/v1/profile/me')).data!)
}

export function useClosure() {
  const { client, refreshSession } = useRuntime()
  return useScopedMutation<boolean>(async (http, cancel) => {
    if (cancel) await http.api().DELETE('/api/v1/profile/closure')
    else await http.api().POST('/api/v1/profile/closure')
    await client.invalidateQueries({ queryKey: ['profile'] })
    await refreshSession()
  })
}

export function useProfileEditor() {
  const { client, refreshSession, sessionEpoch, principal } = useRuntime()
  type ProfileData = components['schemas']['Profile']
  type Patch = components['schemas']['ProfileInputBody']
  const fields = [
    'username',
    'display_name',
    'avatar_url',
    'bio',
    'preferred_school',
    'preferred_locale',
  ] as const
  const privacy = ['show_avatar', 'show_bio', 'show_school'] as const
  const draft = reactive<Record<(typeof fields)[number], string>>({
    username: '',
    display_name: '',
    avatar_url: '',
    bio: '',
    preferred_school: '',
    preferred_locale: '',
  })
  const { data, error, refetch } = useProfile()
  // Keep the last synced profile across locale refetches and 403 cache purges so drafts and errors remain visible.
  const synced = ref<ProfileData>()
  watch(
    [sessionEpoch, () => principal.value?.id],
    () => {
      synced.value = undefined
      for (const field of fields) draft[field] = ''
    },
    { flush: 'sync' },
  )
  watch(
    data,
    (user) => {
      if (!user || !principal.value) return
      const previous = synced.value
      for (const field of fields) {
        if (!previous || draft[field] === previous[field]) draft[field] = user[field]
      }
      synced.value = user
    },
    { immediate: true },
  )
  const activeProfile = computed(() => (principal.value ? synced.value : undefined))
  const changes = computed<Patch>(() =>
    Object.fromEntries(
      fields.filter((k) => draft[k] !== activeProfile.value?.[k]).map((k) => [k, draft[k]]),
    ),
  )
  const save = useScopedMutation<Patch>(async (http, body) => {
    await http.api().PATCH('/api/v1/profile/me', { body })
    client.removeQueries({ queryKey: ['public-profile'] })
    await refetch({ throwOnError: true })
    if (body.username || body.display_name) await refreshSession()
  })
  const privacySave = useScopedMutation<NonNullable<Patch['privacy_settings']>>(
    async (http, body) => {
      await http.api().PATCH('/api/v1/profile/me', { body: { privacy_settings: body } })
      client.removeQueries({ queryKey: ['public-profile'] })
      await refetch({ throwOnError: true })
    },
  )
  function submitProfile() {
    if (!activeProfile.value || busy.value || !Object.keys(changes.value).length) return
    save.mutate(changes.value)
  }
  const busy = computed(() => save.isPending.value || privacySave.isPending.value)
  const dirty = computed(() => !!activeProfile.value && !!Object.keys(changes.value).length)
  return {
    activeProfile,
    draft,
    error,
    busy,
    dirty,
    submitProfile,
    save,
    privacySave,
    privacy,
    refetch,
  }
}
