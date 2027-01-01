<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronUp } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import PageHeader from '../../shared/ui/PageHeader.vue'
import { meGroups, useMeLinks } from './links'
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
const links = useMeLinks()
const parent = computed(() => links.value.find((link) => link.to === route.meta.meParent))
// An explicit parent also covers pages whose URLs are outside its path.
const current = computed(() => {
  if (parent.value) return parent.value.to
  return links.value
    .filter(({ to }) => route.path === to || (to !== '/me' && route.path.startsWith(`${to}/`)))
    .sort((a, b) => b.to.length - a.to.length)[0]?.to
})
const sections = computed(() => [{ id: undefined, title: 'me.title' }, ...meGroups]
  .map(({ id, title }) => ({ title, links: links.value.filter((link) => link.group === id) }))
  .filter((section) => section.links.length))
const nav = ref<HTMLElement>()
const moreAbove = ref(false)
const moreBelow = ref(false)
function measure() {
  const row = nav.value
  moreAbove.value = !!row?.clientHeight && row.scrollTop > 1
  moreBelow.value = !!row?.clientHeight && row.scrollTop + row.clientHeight < row.scrollHeight - 1
}
function reveal(link: EventTarget | null) {
  const row = nav.value
  if (row?.clientHeight && link instanceof HTMLElement) {
    // Scroll only the sidebar. The last link keeps its trailing padding in view.
    const bottom = link === row.lastElementChild ? row.scrollHeight : link.offsetTop + link.offsetHeight
    if (link.offsetTop < row.scrollTop) row.scrollTop = link.offsetTop
    else if (bottom > row.scrollTop + row.clientHeight) row.scrollTop = bottom - row.clientHeight
  }
  measure()
}
watch(
  [nav, links, () => route.path],
  ([row], _, cleanup) => {
    if (!row) return
    const active = () => row.querySelector('[aria-current="page"]')
    reveal(active())
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => reveal(row.querySelector('a:focus') ?? active()))
    observer.observe(row)
    for (const child of row.children) observer.observe(child)
    cleanup(() => observer.disconnect())
  },
  { flush: 'post' },
)
</script>

<template>
  <div class="me">
    <div class="me-sidebar">
      <ChevronUp v-if="moreAbove" class="me-scroll-up" aria-hidden="true" />
      <nav ref="nav" class="me-nav" :aria-label="t('me.title')" @scroll.passive="measure">
        <template v-for="section in sections" :key="section.title">
          <p class="me-nav-title">{{ t(section.title) }}</p>
          <RouterLink
            v-for="link in section.links"
            :key="link.to"
            :to="route.query.school && ['/me/schedule', '/me/resources'].includes(link.to) ? { path: link.to, query: { school: route.query.school } } : link.to"
            :aria-current="current === link.to ? 'page' : undefined"
            @focus="reveal($event.target)"
          >
            <span class="icon-tile" :style="{ '--tile': link.tile }">
              <component :is="link.icon" aria-hidden="true" />
            </span>
            <span class="nav-label">{{ t(link.label) }}</span>
          </RouterLink>
        </template>
      </nav>
      <ChevronDown v-if="moreBelow" class="me-scroll-down" aria-hidden="true" />
    </div>
    <div class="stack-lg me-content">
      <PageHeader
        :title="title"
        :description="description"
        :back="back ?? parent?.to ?? (route.path === '/me' ? undefined : '/me')"
        :back-label="backLabel ?? t(parent?.label ?? 'me.title')"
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
.me-content { min-width: 0; grid-template-columns: minmax(0, 1fr); }
.me { display: grid; grid-template-columns: 15rem minmax(0, 1fr); gap: clamp(1.5rem, 4vw, 3.5rem); align-items: start; }
.me-sidebar { position: sticky; inset-block-start: calc(var(--nav-height) + 1.5rem); }
.me-scroll-up, .me-scroll-down { position: absolute; inset-inline: 0; margin-inline: auto; width: 1.25rem; height: 1.25rem; color: var(--label-2); pointer-events: none; }
.me-scroll-up { inset-block-end: 100%; }
.me-scroll-down { inset-block-start: 100%; }
.me-nav { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); gap: 2px; max-block-size: calc(100dvh - var(--nav-height) - 3.5rem); overflow-y: auto; scrollbar-width: thin; padding-block-end: 1rem; scroll-padding-block-end: 1rem; }
.me-nav-title:not(:first-child) { margin-block-start: .875rem; }
.me-nav-title { padding: 0 .625rem .25rem; color: var(--label-2); font-size: .8125rem; font-weight: 600; }
.me-nav a { display: flex; align-items: center; gap: .625rem; min-height: 42px; padding: .375rem .625rem; border-radius: var(--pill); color: var(--label); font-size: .9375rem; transition: background-color .15s; }
.me-nav .nav-label { overflow-wrap: anywhere; }
.me-nav a:hover { background: var(--fill); text-decoration: none; }
.me-nav a:focus-visible { outline-offset: -3px; }
/* Navigation items share one selected style across the site: the soft accent wash with accent text. */
.me-nav a[aria-current="page"] { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
.me-nav .icon-tile { width: 26px; height: 26px; border-radius: 7px; box-shadow: var(--control-edge); }
.me-nav .icon-tile svg { width: 16px; height: 16px; }
@media (min-width: 761px) and (max-width: 960px) {
  .me { grid-template-columns: minmax(0, 1fr); gap: 1rem; }
  .me-sidebar { position: static; min-width: 0; }
  .me-nav { display: flex; max-width: 100%; overflow-x: auto; padding-block: .25rem; }
  .me-nav a { flex: none; }
  .me-nav-title, .me-scroll-up, .me-scroll-down { display: none; }
}
/* On phones the overview page is the menu, as in iOS Settings. */
/* The desktop sidebar already provides the way back to the personal center. */
@media (min-width: 761px) { .me-content > :deep(.page-header > .page-back[href="/me"]) { display: none; } }
@media (max-width: 760px) {
  .me { grid-template-columns: minmax(0, 1fr); }
  .me-sidebar { display: none; }
}
</style>
