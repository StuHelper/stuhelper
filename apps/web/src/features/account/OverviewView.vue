<script setup lang="ts">
import { computed } from 'vue'
import { Blocks, ChevronRight } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { meLinks, meGroups } from './links'
import { useProfile } from './api'
import ProfileAvatar from './ProfileAvatar.vue'
import MeLayout from './MeLayout.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { errorCode, useCapabilities, useRuntime } from '@stuhelper/vue-core'

const { t } = useI18n()
const { data: profile, error, refetch } = useProfile()
const { has } = useCapabilities()
const { extensions } = useRuntime()
const allMeLinks = computed(() => [
  ...meLinks,
  ...extensions.flatMap((ext) => ext.meNavItems ?? []).map((item) => ({
    to: item.to,
    label: item.label,
    capability: item.capability,
    icon: item.icon ?? Blocks,
    tile: item.tile ?? 'var(--c-blue)',
    group: item.group ?? ('account' as const),
    detail: item.detail,
  })),
])
const menu = computed(() =>
  meGroups
    .map((group) => ({
      ...group,
      links: allMeLinks.value.filter(
        (link) => link.group === group.id && (!link.capability || has(link.capability)),
      ),
    }))
    .filter((group) => group.links.length),
)
</script>

<template>
  <MeLayout :title="t('me.title')">
    <div v-if="profile" class="stack-lg">
      <section class="card profile">
        <div class="profile-head">
          <ProfileAvatar
            class="profile-avatar"
            :nickname="profile.display_name"
            :src="profile.avatar_url"
          />
          <div class="profile-copy">
            <h2 class="truncate">{{ profile.display_name }}</h2>
            <RouterLink class="row subtle badge" :to="'/@' + profile.username">
              <bdi dir="ltr">@{{ profile.username }}</bdi>
            </RouterLink>
          </div>
          <RouterLink class="btn btn-sm" to="/me/profile">{{ t('me.profile.edit') }}</RouterLink>
        </div>
      </section>
      <section
        v-for="group in menu"
        :key="group.id"
        class="section"
        :aria-labelledby="`me-group-${group.id}`"
      >
        <h2 :id="`me-group-${group.id}`" class="d-title">
          {{ t(group.title) }}
        </h2>
        <ul class="group">
          <li v-for="link in group.links" :key="link.to">
            <RouterLink class="group-row has-icon" :to="link.to">
              <span class="icon-tile" :style="{ '--tile': link.tile }">
                <component :is="link.icon" aria-hidden="true" />
              </span>
              <span class="group-body">
                <span class="group-title">{{ t(link.label) }}</span>
                <span v-if="link.detail" class="group-detail">{{ t(link.detail) }}</span>
              </span>
              <ChevronRight class="chevron" aria-hidden="true" />
            </RouterLink>
          </li>
        </ul>
      </section>
    </div>
    <ErrorNotice v-else-if="error" :code="errorCode(error)" @retry="refetch()" />
    <div v-else class="skeleton"><span aria-hidden="true" /></div>
  </MeLayout>
</template>
<style scoped>
.profile { display: grid; gap: 1rem; }
.profile-head { display: flex; flex-wrap: wrap; align-items: center; gap: 1rem; }
.profile-avatar { --avatar: 64px; }
.profile-copy { display: grid; flex: 1 1 12rem; justify-items: start; gap: .25rem; min-width: 0; }
.profile-copy h2 { max-width: 100%; }
.badge { gap: .25rem; margin: 0; }
.badge svg { width: 1rem; height: 1rem; color: var(--accent); }
@media (max-width: 600px) {
  .profile-avatar { --avatar: 48px; }
  .profile-head { gap: .75rem; }
}
</style>
