<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { GraduationCap } from 'lucide-vue-next'
import { errorKey, useScopedQuery } from '@stuhelper/vue-core'
const { t } = useI18n()
const route = useRoute()
const username = () => String(route.params.username)
const { data, error } = useScopedQuery(
  'public-profile',
  async (api) =>
    (await api().GET('/api/v1/users/{username}', { params: { path: { username: username() } } }))
      .data!,
  username,
)
</script>
<template>
  <article class="glass panel centered stack public-profile">
    <template v-if="data">
      <img
        v-if="data.avatar_url"
        :src="data.avatar_url"
        referrerpolicy="no-referrer"
        width="96"
        height="96"
        alt=""
      />
      <h1 dir="auto">{{ data.display_name }}</h1>
      <p class="handle"><bdi dir="ltr" class="accent">@{{ data.username }}</bdi></p>
      <p v-if="data.bio" dir="auto">{{ data.bio }}</p>
      <p v-if="data.preferred_school">
        <GraduationCap :size="20" />
        <bdi>{{ data.preferred_school }}</bdi>
      </p>
    </template>
    <p v-if="error" role="alert">
      <strong v-if="errorKey(error) === 'error.not_found'">404 ·</strong>
      {{ t(errorKey(error)) }}
    </p>
  </article>
</template>
