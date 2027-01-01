<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ChevronRight } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useMeLinks, meGroups } from './links'
import { useProfile } from './api'
import ProfileAvatar from './ProfileAvatar.vue'
import MeLayout from './MeLayout.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { errorCode, useCapabilities, useFormat, useRuntime, useScopedQuery } from '@stuhelper/vue-core'

const { t } = useI18n()
const route = useRoute()
const { data: profile, error, refetch } = useProfile()
const { has } = useCapabilities()
const { extensions } = useRuntime()
const allMeLinks = useMeLinks()
const shortcutPaths = [
  '/me/schedule',
  ...extensions.flatMap((ext) => ext['me.shortcuts'] ?? []),
  '/me/favorites', '/me/notifications', '/me/reviews', '/me/profile',
]
const shortcuts = computed(() => [...new Set(shortcutPaths)]
  .flatMap((path) => allMeLinks.value.filter((link) => link.to === path))
  .slice(0, 3))
const menu = computed(() =>
  meGroups
    .map((group) => ({
      ...group,
      links: allMeLinks.value.filter((link) => link.group === group.id),
    }))
    .filter((group) => group.links.length),
)
const sections = extensions
  .flatMap((ext) => ext.meOverviewSections ?? [])
  .sort((a, b) => (a.order ?? 0) - (b.order ?? 0))
const format = useFormat()
const desktop = window.matchMedia?.('(min-width: 761px)')
const showStats = ref(desktop?.matches ?? true)
function updateStats(event: MediaQueryListEvent) {
  showStats.value = event.matches
}
desktop?.addEventListener('change', updateStats)
onBeforeUnmount(() => desktop?.removeEventListener('change', updateStats))

// These endpoints expose cursors, not totals. Retain only the count in each scoped query.
function useCount(capability: 'reviews' | 'resources' | 'favorites') {
  return useScopedQuery(
    'overview-' + capability,
    async (api, { signal }) => {
      if (!showStats.value || !has(capability)) return null
      let total = 0
      let cursor: string | undefined
      do {
        signal.throwIfAborted()
        const params = { query: { limit: 100, cursor } }
        const { data } = capability === 'reviews'
          ? await api().GET('/api/v1/me/reviews', { params })
          : capability === 'resources'
            ? await api().GET('/api/v1/me/resources', { params })
            : await api().GET('/api/v1/favorites/items', { params })
        total += data!.items.filter((row) => !('kind' in row && row.kind === 'reply')).length
        cursor = data!.next_cursor
      } while (cursor)
      return total
    },
    () => showStats.value && has(capability),
  ).data
}
const stats = [
  { to: '/me/reviews', label: 'browse.reviews', count: useCount('reviews') },
  { to: '/me/resources', label: 'browse.resourcesShort', count: useCount('resources') },
  { to: '/me/favorites', label: 'browse.favorites', count: useCount('favorites') },
]
const visibleStats = computed(() =>
  stats.filter((stat) => allMeLinks.value.some((link) => link.to === stat.to)),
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
      <nav v-if="shortcuts.length" class="me-shortcuts" :aria-label="t('browse.shortcuts')">
        <RouterLink
          v-for="link in shortcuts"
          :key="link.to"
          :to="{ path: link.to, query: { school: route.query.school } }"
          :style="{ '--tile': link.tile }"
        >
          <span class="icon-tile"><component :is="link.icon" aria-hidden="true" /></span>
          {{ t(link.label) }}
        </RouterLink>
      </nav>
      <div v-if="showStats && (visibleStats.length || sections.length)" class="overview-stats">
        <RouterLink
          v-for="stat in visibleStats"
          :key="stat.to"
          :to="stat.to"
          class="card overview-stat"
        >
          <span class="muted small">{{ t(stat.label) }}</span>
          <strong dir="auto">{{ stat.count.value == null ? '—' : format.number(stat.count.value) }}</strong>
        </RouterLink>
        <component
          v-for="section in sections"
          :is="section.component"
          :key="section.id"
          :profile="profile"
        />
      </div>
      <section
        v-for="group in menu"
        :key="group.id"
        class="section phone-menu"
        :aria-labelledby="`me-group-${group.id}`"
      >
        <h2 :id="`me-group-${group.id}`" class="d-title">
          {{ t(group.title) }}
        </h2>
        <ul class="group">
          <li v-for="link in group.links" :key="link.to">
            <RouterLink class="group-row has-icon" :to="route.query.school && ['/me/schedule', '/me/resources'].includes(link.to) ? { path: link.to, query: { school: route.query.school } } : link.to">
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
.me-shortcuts { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: clamp(.5rem, 1.5vw, 1rem); }
.me-shortcuts a { display: grid; align-content: start; justify-items: center; text-align: center; gap: .625rem; padding: 1rem .5rem; color: var(--label); font-size: .875rem; font-weight: 550; overflow-wrap: anywhere; border-radius: var(--radius); background: var(--surface); box-shadow: var(--shadow-card); }
.me-shortcuts a:hover { background: color-mix(in srgb, var(--tile) 17%, var(--surface)); text-decoration: none; }
.me-shortcuts .icon-tile { width: 36px; height: 36px; border-radius: 10px; box-shadow: var(--control-edge); }
.me-shortcuts .icon-tile svg { width: 21px; height: 21px; }
.overview-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr)); gap: 1rem; }
.overview-stat { display: grid; gap: .375rem; color: var(--label); text-align: center; }
.overview-stat strong { font-size: clamp(1.5rem, 2vw, 1.875rem); line-height: 1.15; font-variant-numeric: tabular-nums; }
.overview-stat:hover { color: var(--accent); text-decoration: none; }
@media (min-width: 761px) { .phone-menu { display: none; } }
@media (max-width: 760px) { .overview-stats { display: none; } }
.profile { display: grid; gap: 1rem; }
.profile-head { display: flex; flex-wrap: wrap; align-items: center; gap: 1rem; }
.profile-avatar { --avatar: 64px; }
.profile-copy { display: grid; flex: 1 1 12rem; justify-items: start; gap: .25rem; min-width: 0; }
.profile-copy h2, .profile-copy .badge { min-inline-size: 0; max-inline-size: 100%; }
.profile-copy bdi { overflow-wrap: anywhere; }
.badge { gap: .25rem; margin: 0; }
.badge svg { width: 1rem; height: 1rem; color: var(--accent); }
@media (max-width: 600px) {
  .profile-avatar { --avatar: 48px; }
  .profile-head { gap: .75rem; }
  .profile-copy { flex-basis: 6rem; }
}
</style>
