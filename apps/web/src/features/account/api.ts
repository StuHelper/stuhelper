import { computed, reactive, ref, shallowRef, watch, type ShallowRef } from 'vue'
import { HttpError, type components, type HttpClient } from '@stuhelper/client-core'
import { errorKey, useRuntime, useScopedQuery, useScopedMutation } from '@stuhelper/vue-core'

const preferredSchoolByClient = new WeakMap<
  object,
  ShallowRef<{ epoch: number; slug: string } | undefined>
>()
function preferredSchoolStore(client: object) {
  let store = preferredSchoolByClient.get(client)
  if (!store) {
    store = shallowRef<{ epoch: number; slug: string } | undefined>()
    preferredSchoolByClient.set(client, store)
  }
  return store
}
export function useKnownPreferredSchool() {
  const { client, sessionEpoch } = useRuntime()
  const store = preferredSchoolStore(client)
  return computed(() =>
    store.value?.epoch === sessionEpoch.value ? store.value.slug : undefined,
  )
}

export function useTerms() {
  return useScopedQuery('terms', async (api) => (await api().GET('/api/v1/auth/consents')).data!)
}

export function useConsent() {
  const { refreshSession } = useRuntime()
  const { data, error, refetch } = useTerms()
  const activeSignature = ref('')
  const checked = ref(false)
  const documents = computed(() => data.value?.documents ?? [])
  const pendingDocuments = computed(() => documents.value.filter((d) => !d.accepted))
  const allAccepted = computed(
    () => documents.value.length > 0 && pendingDocuments.value.length === 0,
  )
  const activeVersion = computed(() => data.value?.version ?? '')
  watch(
    data,
    (terms) => {
      const sig =
        terms?.documents
          ?.map((d) => `${d.document_key}:${d.version}:${d.digest}:${d.accepted ? '1' : '0'}`)
          .join('|') ?? ''
      if (sig === activeSignature.value) return
      activeSignature.value = sig
      checked.value = false
    },
    { immediate: true },
  )
  const accept = useScopedMutation<{ document_key: string; version: string }[]>(
    async (http, docs) => {
      try {
        await http.api().POST('/api/v1/auth/consents', {
          body: { documents: docs },
        })
        await refreshSession()
      } catch (err) {
        if (errorKey(err) === 'error.conflict') await refetch()
        throw err
      }
    },
  )
  function submit() {
    if (!checked.value || !pendingDocuments.value.length || accept.isPending.value) return
    accept.mutate(
      pendingDocuments.value.map((d) => ({ document_key: d.document_key, version: d.version })),
    )
  }
  return {
    activeVersion,
    documents,
    pendingDocuments,
    allAccepted,
    checked,
    error,
    accept,
    submit,
    refetch,
  }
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
  const { client, sessionEpoch } = useRuntime()
  const store = preferredSchoolStore(client)
  return useScopedQuery('profile', async (api) => {
    const epoch = sessionEpoch.value
    const data = (await api().GET('/api/v1/profile/me')).data!
    if (epoch === sessionEpoch.value) {
      store.value = data.preferred_school ? { epoch, slug: data.preferred_school } : undefined
    }
    return data
  })
}

export function useClosureStatus() {
  return useScopedQuery(
    'closure-status',
    async (api) => (await api().GET('/api/v1/profile/closure')).data!,
  )
}

export function useClosure() {
  const { client, refreshSession } = useRuntime()
  return useScopedMutation<boolean>(async (http, cancel) => {
    if (cancel) await http.api().DELETE('/api/v1/profile/closure')
    else await http.api().POST('/api/v1/profile/closure')
    await Promise.all([
      client.invalidateQueries({ queryKey: ['profile'] }),
      client.invalidateQueries({ queryKey: ['closure-status'] }),
    ])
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
  const privacy = [
    'show_avatar',
    'show_bio',
    'show_school',
    'show_badge',
    'show_department',
    'show_grade',
    'show_reviews',
    'show_resources',
  ] as const
  const groupCardFields = [
    'school',
    'grade',
    'department',
    'name',
    'student_id',
    'gender',
    'nickname',
  ] as const
  const draft = reactive<Record<(typeof fields)[number], string>>({
    username: '',
    display_name: '',
    avatar_url: '',
    bio: '',
    preferred_school: '',
    preferred_locale: '',
  })
  const { data, error, refetch, queryKey } = useProfile()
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
  const externalAvatarUrl = (user?: ProfileData) =>
    !user || user.avatar_asset_id || !user.avatar_url || user.avatar_url.startsWith('/')
      ? ''
      : user.avatar_url
  const fieldValue = (user: ProfileData, field: (typeof fields)[number]) =>
    field === 'avatar_url' ? externalAvatarUrl(user)
      : field === 'display_name' && user.display_name_review_state === 'pending' && user.pending_display_name
        ? user.pending_display_name : user[field]
  watch(
    data,
    (user) => {
      if (!user || !principal.value) return
      const previous = synced.value
      for (const field of fields) {
        if (!previous || draft[field] === fieldValue(previous, field)) {
          draft[field] = fieldValue(user, field)
        }
      }
      synced.value = user
    },
    { immediate: true },
  )
  const activeProfile = computed(() => (principal.value ? synced.value : undefined))
  const changes = computed<Omit<Patch, 'expected_revision'>>(() =>
    Object.fromEntries(
      fields
        .filter((k) => activeProfile.value && draft[k] !== fieldValue(activeProfile.value, k))
        .map((k) => [k, draft[k]]),
    ),
  )
  const usernameTaken = ref(false)
  async function patch(http: HttpClient, body: Patch) {
    const epoch = sessionEpoch.value
    const key = queryKey.value
    let updated: ProfileData
    try {
      updated = (await http.api().PATCH('/api/v1/profile/me', { body })).data!
    } catch (err) {
      if (err instanceof HttpError && err.status === 409 && epoch === sessionEpoch.value) {
        const latest = await refetch()
        // Both duplicate names and stale revisions return the same conflict code.
        if (body.username && epoch === sessionEpoch.value) {
          usernameTaken.value = !latest.isError && latest.data?.profile_revision === body.expected_revision
        }
      }
      throw err
    }
    if (epoch !== sessionEpoch.value) return
    void client.cancelQueries({ queryKey: key })
    client.setQueryData(key, updated)
    client.removeQueries({ queryKey: ['public-profile'] })
    if (body.username || body.display_name) await refreshSession()
  }
  const save = useScopedMutation<Patch>(patch)
  function patchSetting(http: HttpClient, body: Omit<Patch, 'expected_revision'>) {
    const current = activeProfile.value
    if (!current) throw new HttpError(409, 'conflict')
    return patch(http, { ...body, expected_revision: current.profile_revision })
  }
  const privacySave = useScopedMutation<NonNullable<Patch['privacy_settings']>>(
    (http, privacy_settings) => patchSetting(http, { privacy_settings }),
  )
  const groupCardSave = useScopedMutation<NonNullable<Patch['group_card_consent']>>(
    (http, group_card_consent) => patchSetting(http, { group_card_consent }),
  )
  const avatarSave = useScopedMutation<{ avatar_asset_id?: string; clear_avatar?: boolean }>(
    patchSetting,
  )
  function submitProfile() {
    if (!activeProfile.value || busy.value || !Object.keys(changes.value).length) return
    usernameTaken.value = false
    save.mutate({ ...changes.value, expected_revision: activeProfile.value.profile_revision })
  }
  const busy = computed(
    () =>
      save.isPending.value ||
      privacySave.isPending.value ||
      groupCardSave.isPending.value ||
      avatarSave.isPending.value,
  )
  const dirty = computed(() => !!activeProfile.value && !!Object.keys(changes.value).length)
  return {
    activeProfile,
    draft,
    error,
    busy,
    dirty,
    submitProfile,
    usernameTaken,
    save,
    privacySave,
    groupCardSave,
    avatarSave,
    privacy,
    groupCardFields,
    refetch,
  }
}
