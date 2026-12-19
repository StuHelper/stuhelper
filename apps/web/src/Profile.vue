<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ExternalLink, ShieldCheck } from 'lucide-vue-next'
import { SwitchRoot, SwitchThumb } from 'reka-ui'
import { languageName } from '@stuhelper/i18n'
import type { components } from '@stuhelper/client-core'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'

const { t, locale } = useI18n()
const { locales, client, refreshSession } = useRuntime()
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
const { data, error, refetch } = useScopedQuery(
  'profile',
  async (api) => (await api().GET('/api/v1/profile/me')).data!,
)
// Keep the last synced profile across locale refetches and 403 cache purges so drafts and errors remain visible.
const synced = ref<ProfileData>()
watch(
  data,
  (user) => {
    if (!user) return
    const previous = synced.value
    for (const field of fields) {
      if (!previous || draft[field] === previous[field]) draft[field] = user[field]
    }
    synced.value = user
  },
  { immediate: true },
)
const activeProfile = computed(() => data.value ?? synced.value)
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
const privacySave = useScopedMutation<NonNullable<Patch['privacy_settings']>>(async (http, body) => {
  await http.api().PATCH('/api/v1/profile/me', { body: { privacy_settings: body } })
  client.removeQueries({ queryKey: ['public-profile'] })
  await refetch({ throwOnError: true })
})
function submitProfile() {
  if (busy.value || !Object.keys(changes.value).length) return
  save.mutate(changes.value)
}
const message = computed(() => {
  const key = errorKey(save.error.value)
  if (save.variables.value?.username) {
    if (key === 'error.rate_limited') return t('profile.cooldown')
    if (key === 'error.conflict') return t('profile.taken')
  }
  return t(key)
})
const closure = useScopedMutation<boolean>(async (http, cancel) => {
  if (cancel) await http.api().DELETE('/api/v1/profile/closure')
  else await http.api().POST('/api/v1/profile/closure')
  await refetch({ throwOnError: true })
  await refreshSession()
})
const busy = computed(
  () => save.isPending.value || privacySave.isPending.value || closure.isPending.value,
)
</script>
<template>
  <p v-if="error" role="alert">{{ t(errorKey(error)) }}</p>
  <p v-if="save.error.value" role="alert">{{ message }}</p>
  <p v-if="privacySave.error.value" role="alert">{{ t(errorKey(privacySave.error.value)) }}</p>
  <p v-if="closure.error.value" role="alert">{{ t(errorKey(closure.error.value)) }}</p>
  <div v-if="activeProfile" class="profile-grid">
    <form class="glass panel stack" @submit.prevent="submitProfile" @input="save.reset()">
      <h1>{{ t('profile.title') }}</h1>
      <RouterLink class="inline-link" :to="'/@' + activeProfile.username">
        <bdi dir="ltr">@{{ activeProfile.username }}</bdi>
        · {{ t('profile.public') }}
        <ExternalLink :size="16" />
      </RouterLink>
      <label>
        {{ t('auth.username') }}
        <input
          v-model.trim="draft.username"
          dir="ltr"
          name="username"
          required
          pattern="[a-z][a-z0-9_]{2,31}"
        />
      </label>
      <small v-if="activeProfile.username_changed_at">
        {{
          t('profile.changed', {
            time: new Date(activeProfile.username_changed_at).toLocaleString(locale),
          })
        }}
      </small>
      <label>
        {{ t('profile.name') }}
        <input v-model.trim="draft.display_name" name="display_name" maxlength="80" required />
      </label>
      <label>
        {{ t('profile.avatar') }}
        <input
          v-model.trim="draft.avatar_url"
          type="url"
          name="avatar_url"
          dir="ltr"
          pattern="https://.+"
          maxlength="1024"
          placeholder="https://"
        />
      </label>
      <label>
        {{ t('profile.bio') }}
        <textarea v-model="draft.bio" rows="3" name="bio" maxlength="500" />
      </label>
      <label>
        {{ t('profile.school') }}
        <input v-model.trim="draft.preferred_school" name="preferred_school" maxlength="100" />
      </label>
      <label>
        {{ t('profile.locale') }}
        <select v-model="draft.preferred_locale" name="preferred_locale">
          <option v-for="lang of locales" :key="lang" :value="lang">
            {{ languageName(lang) }}
          </option>
        </select>
      </label>
      <p v-if="save.isSuccess.value && !Object.keys(changes).length" role="status">
        {{ t('profile.saved') }}
      </p>
      <button class="primary" :disabled="busy || !Object.keys(changes).length">
        {{ t('profile.save') }}
      </button>
    </form>
    <aside class="stack">
      <section class="glass panel stack">
        <h2>
          <ShieldCheck :size="23" />
          {{ t('profile.privacy') }}
        </h2>
        <div v-for="field in privacy" :key="field" class="switch-row">
          <span>{{ t('profile.' + field) }}</span>
          <SwitchRoot
            class="switch"
            :data-testid="field"
            :aria-label="t('profile.' + field)"
            :model-value="activeProfile.privacy_settings[field]"
            :disabled="busy"
            @update:model-value="
              (checked) => privacySave.mutate({ [field]: Boolean(checked) })
            "
          >
            <SwitchThumb class="switch-thumb" />
          </SwitchRoot>
        </div>
        <p v-if="privacySave.isSuccess.value" role="status">{{ t('profile.saved') }}</p>
      </section>
      <section class="glass panel stack">
        <h2>{{ t('profile.closure') }}</h2>
        <p v-if="activeProfile.closure_effective_at">
          {{
            t('profile.effective', {
              time: new Date(activeProfile.closure_effective_at).toLocaleString(locale),
            })
          }}
        </p>
        <p v-else>{{ t('profile.grace') }}</p>
        <button
          class="danger"
          :disabled="busy"
          @click="closure.mutate(!!activeProfile.closure_effective_at)"
        >
          {{ activeProfile.closure_effective_at ? t('profile.cancel') : t('profile.request') }}
        </button>
      </section>
    </aside>
  </div>
</template>
