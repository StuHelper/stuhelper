<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import ProfileAvatar from './ProfileAvatar.vue'
import { errorKey, useScopedQuery } from '@stuhelper/vue-core'
const { t } = useI18n()
const route = useRoute()
const username = () => String(route.params.username)
const { data, error, isPending } = useScopedQuery(
  'public-profile',
  async (api) =>
    (await api().GET('/api/v1/users/{username}', { params: { path: { username: username() } } }))
      .data!,
  username,
)
</script>
<template>
  <div v-if="isPending && !data && !error" class="public-profile skeleton" aria-busy="true">
    <span aria-hidden="true" />
  </div>
  <article v-else class="public-profile card stack">
    <template v-if="data">
      <div class="row profile-intro">
        <ProfileAvatar :name="data.display_name" :src="data.avatar_url" />
        <div class="group-body">
          <h1>
            <bdi>{{ data.display_name }}</bdi>
          </h1>
          <p>
            <bdi dir="ltr">@{{ data.username }}</bdi>
          </p>
          <p v-if="data.preferred_school" class="subtle">
            <bdi>{{ data.preferred_school }}</bdi>
          </p>
        </div>
      </div>
      <p v-if="data.bio" class="prewrap">
        <bdi>{{ data.bio }}</bdi>
      </p>
    </template>
    <p v-if="error" role="alert">
      <strong v-if="errorKey(error) === 'error.not_found'">404 ·</strong>
      {{ t(errorKey(error)) }}
    </p>
  </article>
</template>
