<script setup lang="ts">
import CompareTray from '../../features/compare/CompareTray.vue'
import ReviewLauncher from '../../features/academic/ReviewLauncher.vue'
import { writingReview } from '../../features/academic/writing'
import { ChevronDown } from 'lucide-vue-next'
import { useRuntime, useCapabilities, routeAllowed } from '@stuhelper/vue-core'
import logo from '../../../../../assets/logo/mark.svg'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from 'reka-ui'
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  watch,
  watchEffect,
  type Component,
} from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import NotificationBell from '../../features/notifications/NotificationBell.vue'
import SearchPalette from '../../features/search/SearchPalette.vue'
import { products } from '../products'
import AccountMenu from './AccountMenu.vue'
import LocaleSelect from './LocaleSelect.vue'
import ThemeToggle from './ThemeToggle.vue'

// StuHelper is one brand with several products. The bar switches between
// products; the campus product adds its own sub-navigation below the bar.
const { t, locale } = useI18n()
const route = useRoute()
const { routes, sessionEpoch: accountScope, principal } = useRuntime()
const section = computed(() =>
  route.meta.layout === 'me' ? 'me' : String(route.meta.section ?? 'me'),
)
const capabilities = useCapabilities()
const sectionProducts = new Map(
  routes.filter(({ meta }) => meta.product).map(({ meta }) => [meta.section, meta.product]),
)
const product = computed(() => {
  if (section.value === 'me') return 'account'
  if (['portal', 'api', 'store'].includes(section.value)) return section.value
  const owner = route.meta.product ?? sectionProducts.get(section.value)
  const landing = owner && routes.find(({ meta }) => meta.section === owner && meta.menu)
  return landing ? allProducts.find(({ to }) => to === landing.path)?.product ?? 'account' : 'account'
})
const launcherScope = computed<number | undefined>((mounted) => {
  if (
    product.value !== 'campus' ||
    !principal.value ||
    principal.value.consent_required ||
    !capabilities.has('reviews') ||
    writingReview.value
  ) return
  // Both launchers read schools on mount. Wait for campus capabilities before
  // starting those reads, without remounting on every same-session school change.
  if (capabilities.isPending.value && mounted !== accountScope.value) return
  return accountScope.value
})
const showReviewFab = computed(() => launcherScope.value !== undefined && !route.meta.hasLocalComposeAction)
const promotional = computed(() => ['portal', 'api', 'store'].includes(product.value))
const portal = routes.find((item) => item.meta.section === 'portal')!
const campus = routes.find((item) => item.meta.section === 'home')!
const allProducts = [
  { to: campus.path, label: campus.meta.title, product: 'campus' },
  ...routes.flatMap(({ path, meta }) => {
    const key = meta.section
    return meta.menu && (key === 'api' || key === 'store')
      ? [{ to: path, name: products[key].name, product: key }]
      : []
  }),
  { to: portal.path + String(portal.meta.platform), label: 'nav.platform', product: 'platform' },
]
const activeProduct = computed(() =>
  product.value === 'portal' && route.hash === portal.meta.platform ? 'platform' : product.value,
)
// On a phone the bar keeps one product link and moves the rest into the menu: the current
// product, or the campus when the page (portal, account) belongs to no product link.
const inBar = (link: (typeof allProducts)[number]) =>
  link.product === activeProduct.value ||
  (link.product === 'campus' && !allProducts.some((item) => item.product === activeProduct.value))
// Guests see the same five tab destinations. The root enforces membership before mounting any page.
const visibleTabs = computed(() =>
  routes
    .filter(
      ({ meta }) =>
        meta.menu &&
        meta.tab &&
        routeAllowed(
          { ...meta, member: false },
          principal.value,
          capabilities.data.value?.enabled ?? [],
        ),
    )
    .map(({ path, meta }) => ({
      to: path,
      label: String(meta.tab),
      section: meta.section,
      icon: meta.icon as Component,
      campus:
        meta.product === 'home' && !meta.mobileOnly && meta.section !== 'me' && meta.layout !== 'me',
      bottomTab: meta.bottomTab && !meta.desktopOnly,
      preserveSchool: Boolean(path === '/me' || meta.preserveSchool || meta.product === 'home' || meta.kind),
      active: () => section.value === meta.section,
    })),
)
const mobileTabs = computed(() => visibleTabs.value.filter((link) => link.bottomTab))
const mobileSection = computed(() =>
  product.value === 'campus' && !mobileTabs.value.some((link) => link.section === section.value)
    ? 'home'
    : section.value,
)
const visibleSubnav = computed(() => visibleTabs.value.filter((link) => link.campus))
function destination(link: { to: string; preserveSchool?: boolean }) {
  const school = route.params.school || route.query.school
  return school && link.preserveSchool
    ? { path: link.to, query: { school } }
    : link.to
}

watch(
  [() => route.meta.title, section, locale],
  () => {
    const title = route.meta.title ? t(String(route.meta.title)) : ''
    if (section.value === 'api' || section.value === 'store')
      document.title = products[section.value].fullName
    else
      document.title =
        title && section.value !== 'portal' ? `${title} · ${t('brand.name')}` : t('brand.title')
  },
  { immediate: true },
)

// Sticky page elements read --nav-height, which grows while the sub-navigation shows.
watchEffect(() => document.documentElement.classList.toggle('has-subnav', product.value === 'campus'))
onBeforeUnmount(() => document.documentElement.classList.remove('has-subnav'))

// One highlight per navigation row slides to the current link, so a change of
// page reads as movement. Positions are measured because labels differ by language.
const linksRow = ref<HTMLElement>()
const subnavRow = ref<HTMLElement>()
const pill = reactive({ x: 0, width: 0, shown: false, ready: false })
const line = reactive({ x: 0, width: 0, shown: false, ready: false })
function place(row: HTMLElement | undefined, mark: typeof pill) {
  const current = row?.querySelector<HTMLElement>('[aria-current="page"]')
  if (!current) {
    mark.shown = false
    mark.ready = false
    return
  }
  mark.x = current.offsetLeft
  mark.width = current.offsetWidth
  // The first position appears in place; only later changes slide.
  if (mark.shown) mark.ready = true
  mark.shown = true
  return current
}
async function measure() {
  await nextTick()
  place(linksRow.value, pill)
  const active = place(subnavRow.value, line)
  if (active?.offsetWidth) active.scrollIntoView({ inline: 'nearest', block: 'nearest' })
}
watch([() => route.path, section, locale, activeProduct, visibleSubnav], measure, { flush: 'post' })
const scrolled = ref(false)
const onScroll = () => {
  scrolled.value = window.scrollY > 4
}
let resizes: ResizeObserver | undefined
onMounted(() => {
  void measure()
  void document.fonts?.ready.then(measure)
  onScroll()
  window.addEventListener('scroll', onScroll, { passive: true })
  if (typeof ResizeObserver !== 'undefined') {
    resizes = new ResizeObserver(() => void measure())
    if (linksRow.value) resizes.observe(linksRow.value)
    if (subnavRow.value) resizes.observe(subnavRow.value)
  }
})
watch(subnavRow, (el, prev) => {
  if (!resizes) return
  if (prev) resizes.unobserve(prev)
  if (el) resizes.observe(el)
})
onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll)
  resizes?.disconnect()
})

// Move focus to the new page so keyboard and screen-reader users start there.
watch(
  () => route.path,
  async (_path, previous) => {
    if (previous === undefined) return
    await nextTick()
    document.getElementById('main-content')?.focus({ preventScroll: true })
  },
)
</script>

<template>
  <a class="skip-link" href="#main-content">{{ t('shell.skip') }}</a>
  <div
    class="shell"
    :class="{ 'has-tabbar': !promotional, 'has-review-launcher': showReviewFab }"
    :data-product="product"
  >
    <header class="nav" :class="{ scrolled }">
      <div class="container">
        <div class="nav-bar">
          <RouterLink class="brand" to="/" :aria-label="t('brand.home')">
            <img :src="logo" alt="" width="26" height="26" />
            <span class="brand-name">{{ t('brand.name') }}</span>
          </RouterLink>
          <nav ref="linksRow" class="nav-links" :aria-label="t('nav.primary')">
            <span
              class="nav-pill"
              :class="{ shown: pill.shown, ready: pill.ready }"
              :style="{ left: `${pill.x}px`, width: `${pill.width}px` }"
              aria-hidden="true"
            />
            <RouterLink
              v-for="link in allProducts"
              :key="link.to"
              :to="link.to"
              :class="{ 'other-product': !inBar(link) }"
              :aria-current="activeProduct === link.product ? 'page' : undefined"
            >
              {{ 'label' in link ? t(link.label) : link.name }}
            </RouterLink>
            <!-- The narrowest phones (and long translations) cannot fit every product: the bar keeps
                 the current one and lists the rest in a keyboard-accessible menu instead of
                 cutting them off at the edge. -->
            <DropdownMenuRoot :modal="false" :dir="locale === 'ar-EG' ? 'rtl' : 'ltr'">
              <DropdownMenuTrigger class="product-menu" :aria-label="t('nav.products')">
                <ChevronDown aria-hidden="true" />
              </DropdownMenuTrigger>
              <DropdownMenuPortal>
                <DropdownMenuContent class="menu" align="start" :side-offset="8">
                  <DropdownMenuItem v-for="link in allProducts" :key="link.to" as-child>
                    <RouterLink
                      class="menu-item"
                      :to="link.to"
                      :aria-current="activeProduct === link.product ? 'page' : undefined"
                    >
                      {{ 'label' in link ? t(link.label) : link.name }}
                    </RouterLink>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenuPortal>
            </DropdownMenuRoot>
          </nav>
          <div class="nav-tools">
            <SearchPalette
              v-if="!promotional && capabilities.has('search') && !principal?.consent_required"
              :key="'search-' + accountScope"
            />
            <NotificationBell
              v-if="!promotional && principal && !principal.consent_required && capabilities.has('notifications')"
              :key="accountScope"
            />
            <ThemeToggle class="bar-setting" />
            <LocaleSelect class="bar-setting" />
            <AccountMenu />
          </div>
        </div>
      </div>
      <nav v-if="product === 'campus'" class="subnav" :aria-label="t('nav.campusSections')">
        <div class="container subnav-container">
          <div ref="subnavRow" class="subnav-row">
            <span
              class="subnav-line"
              :class="{ shown: line.shown, ready: line.ready }"
              :style="{ left: `${line.x}px`, width: `${line.width}px` }"
              aria-hidden="true"
            />
            <RouterLink
              v-for="link in visibleSubnav"
              :key="link.to"
              :to="destination(link)"
              :aria-current="link.active() ? 'page' : undefined"
            >
              <component :is="link.icon" aria-hidden="true" />
              {{ t(link.label) }}
            </RouterLink>
          </div>
          <ReviewLauncher
            v-if="launcherScope !== undefined"
            :key="launcherScope"
            variant="bar"
            :secondary="!!route.meta.hasLocalComposeAction"
          />
        </div>
      </nav>
    </header>
    <main id="main-content" class="container shell-main" tabindex="-1">
      <CompareTray v-if="principal && capabilities.has('reviews')" />
      <slot />
    </main>
    <footer class="shell-footer">
      <div class="container footer-row">
        <span class="footer-brand">{{ t('brand.name') }}</span>
        <nav class="footer-links" :aria-label="t('nav.products')">
          <RouterLink v-for="link in allProducts" :key="link.product" :to="link.to">
            {{ 'label' in link ? t(link.label) : link.name }}
          </RouterLink>
          <template v-if="capabilities.has('legal')">
            <RouterLink to="/legal/terms">{{ t('consent.documents.terms') }}</RouterLink>
            <RouterLink to="/legal/privacy">{{ t('consent.documents.privacy') }}</RouterLink>
          </template>
          <a href="mailto:feedback@stuhelper.com">{{ t('shell.contact') }}</a>
        </nav>
        <span class="footer-note">{{ t('shell.footer') }}</span>
        <!-- On narrow phones appearance and language move here, so the bar keeps room for the products. -->
        <div class="footer-settings">
          <ThemeToggle />
          <LocaleSelect />
        </div>
      </div>
    </footer>
    <nav v-if="!promotional" class="tabbar" :aria-label="t('nav.campusSections')">
      <RouterLink
        v-for="tab in mobileTabs"
        :key="tab.to"
        class="tabbar-item"
        :to="destination(tab)"
        :aria-current="mobileSection === tab.section ? 'page' : undefined"
      >
        <component
          :is="tab.icon"
          :stroke-width="mobileSection === tab.section ? 2.3 : 1.8"
          aria-hidden="true"
        />
        <span>{{ t(tab.label) }}</span>
      </RouterLink>
      <div v-if="showReviewFab" class="launcher-phone">
        <ReviewLauncher :key="launcherScope" variant="fab" />
      </div>
    </nav>
  </div>
</template>
<style scoped>
.skip-link { position: fixed; inset-block-start: .5rem; inset-inline-start: .5rem; z-index: 100; padding: .5rem 1rem; border-radius: var(--pill); background: var(--button-fill); color: #fff; transform: translateY(-200%); }
.skip-link:focus { transform: none; }
.shell { display: flex; flex-direction: column; min-height: 100dvh; }
/*
 * Navigation floats above the page as glass capsules, as in iOS 26. The header
 * itself is transparent and lets clicks through; a soft fade under it keeps
 * scrolled content from colliding with the capsules.
 */
.nav { view-transition-name: shell-nav; position: sticky; inset-block-start: 0; z-index: 40; padding-block-start: .625rem; pointer-events: none; }
.nav::before { content: ""; position: absolute; inset: 0 0 -1.25rem; z-index: -1; background: linear-gradient(var(--bg) 30%, transparent); opacity: .92; -webkit-backdrop-filter: blur(10px); backdrop-filter: blur(10px); mask-image: linear-gradient(#000 55%, transparent); -webkit-mask-image: linear-gradient(#000 55%, transparent); }
.nav-bar, .subnav-row { pointer-events: auto; background: var(--glass); box-shadow: var(--glass-edge), var(--glass-shadow); -webkit-backdrop-filter: var(--glass-filter); backdrop-filter: var(--glass-filter); transition: box-shadow .3s; }
.nav-bar { display: flex; align-items: center; gap: 1.25rem; height: 52px; padding-inline: 1rem .5rem; border-radius: var(--pill); }
.nav.scrolled .nav-bar, .nav.scrolled .subnav-row { box-shadow: var(--glass-edge), 0 2px 4px rgb(0 0 0 / 5%), 0 18px 40px -12px rgb(0 0 0 / 24%); }
.brand { display: inline-flex; flex: none; align-items: center; gap: .5rem; color: var(--label); font-size: 1.0625rem; font-weight: 700; letter-spacing: -.01em; }
.brand:hover { text-decoration: none; color: var(--label); }
.brand img { border-radius: 6px; object-fit: contain; transition: transform .5s var(--spring); }
.brand:hover img { transform: rotate(-10deg) scale(1.1); }
.brand:active img { transform: scale(.92); }
.nav-links { position: relative; display: flex; flex: none; align-items: center; gap: .125rem; }
.nav-pill, .subnav-line { position: absolute; inset-block: 50% auto; border-radius: var(--pill); background: var(--fill); box-shadow: var(--control-edge); opacity: 0; translate: 0 -50%; pointer-events: none; }
.nav-pill { height: 2.125rem; }
.subnav-line { height: 2rem; background: var(--accent-soft); box-shadow: none; }
.nav-pill.shown, .subnav-line.shown { opacity: 1; }
.nav-pill.ready, .subnav-line.ready { transition: left .5s var(--ease), width .5s var(--ease), opacity .2s; }
.nav-links a { position: relative; padding: .3125rem .875rem; border-radius: var(--pill); color: var(--label-2); font-size: .9375rem; white-space: nowrap; transition: color .2s, transform .3s var(--spring); }
.nav-links a:hover { color: var(--label); text-decoration: none; }
.nav-links a[aria-current="page"] { color: var(--label); font-weight: 600; }
.nav-links a:active { transform: scale(.94); }
.product-menu { display: none; }
.nav-tools { container: nav-tools / inline-size; display: flex; flex: 1; justify-content: flex-end; align-items: center; gap: .375rem; min-width: 0; }
/* Shrink only search when space is limited. Keep the avatar and buttons at full size. */
.nav-tools > :deep(*) { flex-shrink: 0; }
.subnav-container { display: flex; align-items: center; justify-content: space-between; gap: .75rem; }
.subnav-container :deep(.launcher-bar) { pointer-events: auto; box-shadow: var(--glass-shadow); }
.launcher-phone { display: none; }
.subnav { margin-block-start: .5rem; animation: subnav-in .45s var(--ease-out) both; }
@keyframes subnav-in { from { opacity: 0; transform: translateY(-8px) scale(.97); } }
.subnav-row { position: relative; display: flex; align-items: center; gap: .125rem; width: fit-content; min-width: 0; max-width: 100%; height: 40px; padding-inline: .25rem; overflow-x: auto; border-radius: var(--pill); scrollbar-width: none; }
.subnav-row a { position: relative; display: inline-flex; flex: none; align-items: center; gap: .375rem; height: 2rem; padding-inline: .75rem; border-radius: var(--pill); color: var(--label-2); font-size: .875rem; white-space: nowrap; transition: color .2s, transform .3s var(--spring); }
.subnav-row a:hover { color: var(--label); text-decoration: none; }
.subnav-row a:active { transform: scale(.94); }
.subnav-row a svg { width: 16px; height: 16px; transition: transform .4s var(--spring); }
.subnav-row a:hover svg { transform: translateY(-1px) scale(1.08); }
.subnav-row a[aria-current="page"] { color: var(--accent); font-weight: 600; }
.shell-main { min-inline-size: 0; flex: 1; min-height: calc(100dvh - var(--nav-height)); view-transition-name: page; padding-block: clamp(1.25rem, 2.2vw, 2rem) clamp(2.5rem, 5vw, 4rem); }
.shell-footer { padding-block: 1.25rem; box-shadow: inset 0 .5px 0 var(--separator); color: var(--label-3); font-size: .8125rem; }
.footer-row { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem 1.5rem; }
.footer-brand { color: var(--label-2); font-weight: 650; }
.footer-links { display: flex; flex-wrap: wrap; gap: .25rem 1.25rem; }
.footer-links a { color: var(--label-3); }
.footer-links a { transition: color .2s; }
.footer-links a:hover { color: var(--label); text-decoration: none; }
.footer-note { margin-inline-start: auto; }
.footer-settings { display: none; }
.tabbar { display: none; view-transition-name: shell-tabbar; }

@media (min-width: 761px) and (max-width: 940px) {
  .nav-bar { gap: .625rem; }
  .nav-links { flex: 0 1 auto; min-width: 0; overflow-x: auto; scrollbar-width: none; }
  .nav-tools { flex: none; container-type: normal; }
  .nav-links a { padding-inline: .5rem; font-size: .875rem; }
  .nav-tools { gap: .25rem; }
}

/* The narrowest phones keep just the mark to leave room for products and tools. */
@media (max-width: 480px) {
  .brand-name { display: none; }
  .nav-bar { gap: .375rem; padding-inline: .75rem .375rem; }
  .nav-tools :deep(.bar-setting) { display: none; }
  .footer-settings { display: flex; gap: .25rem; margin-inline-start: auto; }
  .nav-links a { padding-inline: .625rem; font-size: .875rem; }
  .nav-links a.other-product { display: none; }
  .product-menu { display: inline-flex; align-items: center; gap: .25rem; min-block-size: 40px; min-inline-size: 40px; justify-content: center; padding: 0 .375rem; border: 0; border-radius: var(--pill); background: none; color: var(--label-2); font: inherit; font-size: .875rem; cursor: pointer; }
  .product-menu:hover, .product-menu[data-state="open"] { background: var(--fill); color: var(--label); }
  .product-menu svg { width: 16px; height: 16px; }
  /* Appearance and language also sit in the account menu here (AccountMenu), not only in the footer. */
}

@media (max-width: 760px) {
  .nav-bar { gap: .625rem; }
  /* Tools stay in place while product links scroll within their own area. */
  .nav-links { flex: 1 1 auto; min-width: 0; overflow-x: auto; scrollbar-width: none; }
  .nav-links a { flex: none; }
  /* Size containers have zero intrinsic width. Let tools size to content on narrow screens. */
  .nav-tools { container-type: normal; flex: none; gap: .125rem; }
  .subnav { display: none; }
  .launcher-phone { display: grid; place-items: center; min-width: 0; }
  .shell-main { padding-block: 1.25rem 2.5rem; }
  .footer-note { margin-inline-start: 0; }
  .has-tabbar .shell-footer { padding-block-end: calc(var(--tab-height) + var(--safe-bottom) + 1.25rem); }
  .has-review-launcher .tabbar { grid-template-columns: repeat(5, minmax(0, 1fr)) 48px; --review-launcher-size: 44px; }

  /* The tab bar is a floating glass capsule; the current tab sits in a lozenge. */
  .tabbar {
    position: fixed;
    inset: auto .75rem calc(.5rem + var(--safe-bottom));
    z-index: 40;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    height: 60px;
    padding: 4px;
    border-radius: var(--pill);
    background: var(--glass);
    box-shadow: var(--glass-edge), var(--glass-shadow);
    -webkit-backdrop-filter: var(--glass-filter);
    backdrop-filter: var(--glass-filter);
  }
  .tabbar-item { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 1px; min-width: 0; padding-inline: 2px; border-radius: var(--pill); color: var(--label-2); font-size: 11px; font-weight: 550; line-height: 1.15; transition: transform .3s var(--spring), background-color .3s, color .2s; }
  .tabbar-item:hover { text-decoration: none; }
  .tabbar-item:active { transform: scale(.9); }
  .tabbar-item svg { flex: none; width: 22px; height: 22px; }
  /* Long labels (Arabic, Russian) take two balanced lines instead of an ellipsis; the item stays 52px tall. */
  .tabbar-item span { display: -webkit-box; max-width: 100%; overflow: hidden; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; text-align: center; text-wrap: balance; overflow-wrap: break-word; }
  .tabbar-item[aria-current="page"] { background: var(--fill); color: var(--accent); }
}
</style>
