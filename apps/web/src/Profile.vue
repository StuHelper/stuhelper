<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ExternalLink, ShieldCheck } from 'lucide-vue-next'
import { languageName } from '@stuhelper/i18n'
import type { components } from '@stuhelper/client-core'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'

const props = defineProps<{ refresh: () => Promise<unknown> }>()
const { t, locale } = useI18n()
const { locales, client } = useRuntime()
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
watch(
  data,
  (user, previous) => {
    if (!user) return
    for (const field of fields) {
      if (!previous || draft[field] === previous[field]) draft[field] = user[field]
    }
  },
  { immediate: true },
)
const changes = computed<Patch>(() =>
  Object.fromEntries(fields.filter((k) => draft[k] !== data.value?.[k]).map((k) => [k, draft[k]])),
)
const save = useScopedMutation<Patch>(async (http, body) => {
  await http.api().PATCH('/api/v1/profile/me', { body })
  client.removeQueries({ queryKey: ['public-profile'] })
  await refetch({ throwOnError: true })
  if (body.username || body.display_name) await props.refresh()
})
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
  await props.refresh()
})
const busy = computed(() => save.isPending.value || closure.isPending.value)
</script>
<template>
  <p v-if="error" role="alert">{{ t(errorKey(error)) }}</p>
  <div v-if="data" class="profile-grid">
    <form class="glass panel stack" @submit.prevent="save.mutate(changes)">
      <h1>{{ t('profile.title') }}</h1>
      <RouterLink class="inline-link" :to="'/@' + data.username">
        <bdi dir="ltr">@{{ data.username }}</bdi>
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
      <small v-if="data.username_changed_at">
        {{
          t('profile.changed', { time: new Date(data.username_changed_at).toLocaleString(locale) })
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
      <p v-if="save.error.value" role="alert">{{ message }}</p>
      <p v-else-if="save.isSuccess.value && !Object.keys(changes).length" role="status">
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
        <button
          v-for="field in privacy"
          :key="field"
          role="switch"
          :aria-checked="data.privacy_settings[field]"
          :data-testid="field"
          :disabled="busy"
          @click="save.mutate({ privacy_settings: { [field]: !data.privacy_settings[field] } })"
        >
          {{ t('profile.' + field) }}
          <span />
        </button>
      </section>
      <section class="glass panel stack">
        <h2>{{ t('profile.closure') }}</h2>
        <p v-if="data.closure_effective_at">
          {{
            t('profile.effective', {
              time: new Date(data.closure_effective_at).toLocaleString(locale),
            })
          }}
        </p>
        <p v-else>{{ t('profile.grace') }}</p>
        <p v-if="closure.error.value" role="alert">{{ t(errorKey(closure.error.value)) }}</p>
        <button
          class="danger"
          :disabled="busy"
          @click="closure.mutate(!!data.closure_effective_at)"
        >
          {{ data.closure_effective_at ? t('profile.cancel') : t('profile.request') }}
        </button>
      </section>
    </aside>
  </div>
</template>
