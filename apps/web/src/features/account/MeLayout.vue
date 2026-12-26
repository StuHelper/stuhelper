<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import PageHeader from '../../shared/ui/PageHeader.vue'
import { useMeLinks } from './links'
import RequireSignIn from './RequireSignIn.vue'

// Shared frame of the personal center: one heading, section links and the
// sign-in boundary for private pages.
withDefaults(
  defineProps<{
    title: string
    description?: string
    requireSignIn?: boolean
    back?: string
    backLabel?: string
  }>(),
  { description: '', requireSignIn: true, back: undefined, backLabel: undefined },
)
const { t } = useI18n()
const route = useRoute()
const covers = (to: string) => route.path === to || (to !== '/me' && route.path.startsWith(`${to}/`))
// The most specific link wins.
const current = (to: string) =>
  covers(to) &&
  !links.value.some((link) => link.to !== to && link.to.startsWith(`${to}/`) && covers(link.to))
const links = useMeLinks()
const nav = ref<HTMLElement>()
watch(
  [nav, links, () => route.path],
  ([row]) => {
    if (!row?.clientHeight) return
    const active = row.querySelector<HTMLElement>('[aria-current="page"]')
    if (!active) return
    if (active.offsetTop < row.scrollTop) row.scrollTop = active.offsetTop
    else if (active.offsetTop + active.offsetHeight > row.scrollTop + row.clientHeight)
      row.scrollTop = active.offsetTop + active.offsetHeight - row.clientHeight
  },
  { flush: 'post' },
)
</script>

<template>
  <div class="me">
    <nav ref="nav" class="me-nav" :aria-label="t('me.title')">
      <p class="me-nav-title">
        {{ t('me.title') }}
      </p>
      <RouterLink
        v-for="link in links"
        :key="link.to"
        :to="link.to"
        :aria-current="current(link.to) ? 'page' : undefined"
      >
        <span class="icon-tile" :style="{ '--tile': link.tile }">
          <component :is="link.icon" aria-hidden="true" />
        </span>
        <span class="nav-label">{{ t(link.label) }}</span>
      </RouterLink>
    </nav>
    <div class="stack-lg me-content">
      <PageHeader
        :title="title"
        :description="description"
        :back="back ?? (route.path === '/me' ? undefined : '/me')"
        :back-label="backLabel ?? t('me.title')"
      >
        <template v-if="$slots.actions" #actions>
          <slot name="actions" />
        </template>
      </PageHeader>
      <RequireSignIn v-if="requireSignIn">
        <slot />
      </RequireSignIn>
      <slot v-else />
    </div>
  </div>
</template>
<style scoped>
.me { display: grid; grid-template-columns: 15rem minmax(0, 1fr); gap: clamp(1.5rem, 4vw, 3.5rem); align-items: start; }
.me-nav { grid-template-columns: minmax(0, 1fr); max-block-size: calc(100dvh - var(--nav-height) - 2.5rem); overflow-y: auto; scrollbar-width: thin; position: sticky; inset-block-start: calc(var(--nav-height) + 1.5rem); display: grid; gap: 2px; }
.me-nav-title { padding: 0 .625rem .625rem; color: var(--label-3); font-size: .8125rem; font-weight: 550; }
.me-nav a { display: flex; align-items: center; gap: .625rem; min-height: 42px; padding: .375rem .625rem; border-radius: var(--pill); color: var(--label); font-size: .9375rem; transition: background-color .15s; }
.me-nav .nav-label { overflow-wrap: anywhere; }
.me-nav a:hover { background: var(--fill); text-decoration: none; }
/* Navigation items share one selected style across the site: the soft accent wash with accent text. */
.me-nav a[aria-current="page"] { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
.me-nav .icon-tile { width: 26px; height: 26px; border-radius: 7px; }
.me-nav .icon-tile svg { width: 16px; height: 16px; }
/* On phones the overview page is the menu, as in iOS Settings. */
/* The desktop sidebar already provides the way back to the personal center. */
@media (min-width: 761px) { .me-content > :deep(.page-header > .page-back[href="/me"]) { display: none; } }
@media (max-width: 760px) {
  .me { grid-template-columns: minmax(0, 1fr); }
  .me-nav { display: none; }
}
</style>
