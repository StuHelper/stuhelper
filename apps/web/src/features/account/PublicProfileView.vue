<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useErrorText, errorKey, useRuntime } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import ProfileAvatar from './ProfileAvatar.vue'
import { usePublicProfile } from './api'
const props = defineProps<{ username?: string; preview?: boolean }>()
const route = useRoute()
const { t } = useI18n()
const { extensions } = useRuntime()
const { data, error, isPending, refetch } = usePublicProfile(
  () => props.username ?? String(route.params.username),
)
const profileSections = computed(() =>
  extensions
    .flatMap((ext) => ext.profileSections ?? [])
    .slice()
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0)),
)
const errorText = useErrorText()
</script>

<template>
  <div :class="{ 'public-profile': !preview }">
    <p v-if="error" role="alert" class="notice notice-error">
      <strong v-if="errorKey(error) === 'error.not_found'">404 ·</strong>
      {{ errorText(error) }}
      <button v-if="errorKey(error) !== 'error.not_found'" class="btn btn-sm" @click="refetch()">
        {{ t('common.retry') }}
      </button>
    </p>
    <AsyncState v-else :status="isPending ? 'loading' : 'ready'" skeleton="detail">
      <article v-if="data" class="stack" :class="{ card: !preview }">
        <div class="row profile-intro">
          <ProfileAvatar :nickname="data.display_name" :src="data.avatar_url" />
          <div class="group-body">
            <component :is="preview ? 'b' : 'h1'">
              <bdi>{{ data.display_name }}</bdi>
            </component>
            <span>
              <bdi dir="ltr">@{{ data.username }}</bdi>
            </span>
            <span v-if="data.preferred_school" class="subtle">
              <bdi>{{ data.preferred_school }}</bdi>
            </span>
          </div>
        </div>
        <p v-if="data.bio" class="prewrap" dir="auto">
          {{ data.bio }}
        </p>
        <component
          v-for="slot in profileSections"
          :key="slot.id"
          :is="slot.component"
          :profile="data"
        />
        <div v-if="preview" class="row">
          <RouterLink class="btn btn-sm" :to="'/@' + data.username">
            {{ t('profile.openPublic') }}
          </RouterLink>
        </div>
      </article>
    </AsyncState>
  </div>
</template>
<style scoped>
.public-profile { max-inline-size: 42rem; margin-inline: auto; }
.profile-intro { flex-wrap: nowrap; gap: 1rem; }
.avatar { --avatar: 56px; }
</style>
