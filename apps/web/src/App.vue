<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronDown, Globe, LockKeyhole, X } from 'lucide-vue-next'
import {
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from 'reka-ui'
import { direction } from '@stuhelper/i18n'
import {
  ContentGuardSlot,
  LanguagePicker,
  oidcLoginUrl,
  useNavigation,
  useSession,
  useRuntime,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
import { products } from './products'
import AccountMenu from './AccountMenu.vue'
import ConsentGate from './ConsentGate.vue'
import SignIn from './SignIn.vue'
import ThemeToggle from './ThemeToggle.vue'

const { t, locale } = useI18n()
const route = useRoute()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const { current, localAuth, oidc, ready } = useNavigation()
const signInOpen = ref(false)
const requiresLogin = computed(() => route.meta.member && !principal.value)
const { routes } = useRuntime()
const product = computed(() => route.meta.product ?? 'campus')
const promotional = computed(() => product.value !== 'campus')
const portal = routes.find((item) => item.meta.product === 'portal')!
const activeProduct = computed(() =>
  product.value === 'portal' && route.hash === portal.meta.platform ? 'platform' : product.value,
)
const productLinks = [
  ...routes.flatMap<{ product: string; to: string } & ({ label: string } | { name: string })>(
    ({ meta, path }) => {
      if (!meta.menu) return []
      const product = meta.product
      if (product === 'campus') return [{ product, to: path, label: meta.title }]
      if (product === 'api' || product === 'store')
        return [{ product, to: path, name: products[product].name }]
      return []
    },
  ),
  {
    to: { path: portal.path, hash: String(portal.meta.platform) },
    label: 'nav.platform',
    product: 'platform',
  },
]
const inBar = (link: (typeof productLinks)[number]) =>
  link.product === activeProduct.value ||
  (link.product === 'campus' && !productLinks.some((item) => item.product === activeProduct.value))
const tabItems = routes.filter(({ meta }) => meta.menu && meta.tab)
const desktopItems = tabItems.filter(({ meta }) => !meta.mobileOnly)
const selected = computed(() => route.meta.parent ?? route.path)
const switcher = computed(() =>
  promotional.value
    ? productLinks
    : [
        { to: portal.path, label: 'catalog.portal', product: 'portal' },
        ...productLinks.filter((link) => link.product !== 'campus'),
      ],
)
function destination(path: string) {
  if (!route.query.school || path === '/search' || path === '/profile') return path
  return { path, query: { school: route.query.school } }
}
function currentReturnTo() {
  const base = import.meta.env.BASE_URL.endsWith('/')
    ? import.meta.env.BASE_URL
    : import.meta.env.BASE_URL + '/'
  const url = new URL(route.fullPath.replace(/^\//, ''), location.origin + base)
  return url.pathname + url.search
}
const pureSso = computed(() => oidc.value && !localAuth.value)

watchEffect(() => {
  if (product.value === 'api' || product.value === 'store') {
    document.title = products[product.value].fullName
    return
  }
  const key = current.value?.title ?? 'common.home'
  document.title = 'StuHelper · ' + t(key)
})
watch([principal, () => route.path], () => {
  signInOpen.value = false
})
watch(signInOpen, () => {
  login.reset()
})

const scrolled = ref(false)
const links = ref<HTMLElement>()
const pill = ref<{ left: string; width: string; ready: boolean }>()
function measure() {
  const currentLink = links.value?.querySelector<HTMLElement>('[aria-current="page"]')
  if (!currentLink || currentLink.offsetWidth === 0) {
    pill.value = undefined
    return
  }
  const readyToSlide = !!pill.value
  pill.value = {
    left: currentLink.offsetLeft + 'px',
    width: currentLink.offsetWidth + 'px',
    ready: readyToSlide,
  }
}
function trackScroll() {
  scrolled.value = window.scrollY > 4
}
let resize: ResizeObserver | undefined
watch([() => route.path, () => route.hash, () => route.matched.length, locale], measure, {
  flush: 'post',
})
onMounted(() => {
  measure()
  void document.fonts?.ready.then(measure)
  trackScroll()
  window.addEventListener('scroll', trackScroll, { passive: true })
  resize = new ResizeObserver(measure)
  if (links.value) resize.observe(links.value)
})
onBeforeUnmount(() => {
  resize?.disconnect()
  window.removeEventListener('scroll', trackScroll)
})
</script>
<template>
  <div class="shell" :class="{ 'has-tabbar': !promotional }" :data-product="product">
    <header class="nav" :class="{ scrolled }">
      <div class="container">
        <div class="nav-bar">
          <RouterLink class="brand" to="/" aria-label="StuHelper">
            <img :src="logo" alt="" width="26" height="26" />
            <span class="brand-name">StuHelper</span>
          </RouterLink>
          <nav ref="links" class="nav-links" :aria-label="t('nav.primary')">
            <span
              v-if="pill"
              aria-hidden="true"
              class="nav-pill"
              :class="{ ready: pill.ready }"
              :style="{ left: pill.left, width: pill.width }"
            />
            <template v-if="promotional">
              <RouterLink
                v-for="link in productLinks"
                :key="link.product"
                :to="link.to"
                :class="{ 'other-product': !inBar(link) }"
                :aria-current="activeProduct === link.product ? 'page' : undefined"
              >
                {{ 'label' in link ? t(link.label) : link.name }}
              </RouterLink>
            </template>
            <template v-else>
              <RouterLink
                v-for="item in desktopItems"
                :key="item.path"
                :to="destination(item.path)"
                :aria-current="selected === item.path ? 'page' : undefined"
              >
                {{ t(String(item.meta.tab)) }}
              </RouterLink>
            </template>
            <DropdownMenuRoot :modal="false" :dir="direction(locale)">
              <DropdownMenuTrigger class="product-menu" :aria-label="t('nav.products')">
                <ChevronDown aria-hidden="true" />
              </DropdownMenuTrigger>
              <DropdownMenuPortal>
                <DropdownMenuContent class="menu" align="start" :side-offset="8">
                  <DropdownMenuItem v-for="link in switcher" :key="link.product" as-child>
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
            <ThemeToggle />
            <span class="locale">
              <Globe aria-hidden="true" />
              <LanguagePicker class="locale-select" />
            </span>
            <AccountMenu v-if="principal" :principal="principal" @logout="logout.mutate()" />
            <a
              v-else-if="!loading && pureSso"
              class="btn btn-sm btn-primary"
              data-testid="sign-in"
              :href="oidcLoginUrl(currentReturnTo())"
            >
              {{ t('auth.login') }}
            </a>
            <DialogRoot v-else-if="!loading && (localAuth || oidc)" v-model:open="signInOpen">
              <DialogTrigger class="btn btn-sm btn-primary" data-testid="sign-in">
                {{ t('auth.login') }}
              </DialogTrigger>
              <DialogPortal>
                <DialogOverlay class="sheet-overlay" />
                <DialogContent class="sheet" :aria-describedby="undefined">
                  <span class="sheet-grabber" aria-hidden="true" />
                  <div class="sheet-head">
                    <DialogTitle class="sheet-title">{{ t('auth.login') }}</DialogTitle>
                    <DialogClose class="btn btn-icon btn-ghost" :aria-label="t('auth.close')">
                      <X aria-hidden="true" />
                    </DialogClose>
                  </div>
                  <SignIn
                    :local-auth="localAuth"
                    :oidc="oidc"
                    :login="login"
                    :return-to="currentReturnTo()"
                  />
                </DialogContent>
              </DialogPortal>
            </DialogRoot>
          </div>
        </div>
      </div>
    </header>
    <main class="container shell-main">
      <div v-if="logoutUnconfirmed" class="notice notice-warning">
        <p role="alert">{{ t('auth.logoutUnconfirmed') }}</p>
        <button class="btn btn-sm" :disabled="logout.isPending.value" @click="logout.mutate()">
          {{ t('auth.retryLogout') }}
        </button>
      </div>
      <ContentGuardSlot>
        <ConsentGate
          v-if="
            principal?.consent_required &&
            (route.meta.member || product === 'portal' || route.meta.product === 'campus')
          "
          @logout="logout.mutate()"
        />
        <section v-else-if="requiresLogin && !loading && ready" id="login" class="card sign-in">
          <span class="sign-in-icon" aria-hidden="true"><LockKeyhole /></span>
          <h1>{{ t('account.signInRequired') }}</h1>
          <p class="muted">{{ t('account.signInHint') }}</p>
          <a v-if="pureSso" class="btn btn-primary" :href="oidcLoginUrl(currentReturnTo())">
            {{ t('auth.login') }}
          </a>
          <div v-else-if="oidc || localAuth" class="sign-in-body stack">
            <SignIn
              :local-auth="localAuth"
              :oidc="oidc"
              :login="login"
              :return-to="currentReturnTo()"
            />
          </div>
          <p v-else role="alert">{{ t('error.unauthorized') }}</p>
        </section>
        <RouterView v-else-if="current && !loading" />
        <p v-else-if="!loading && !requiresLogin">{{ t('error.not_found') }}</p>
      </ContentGuardSlot>
    </main>
    <footer class="shell-footer">
      <div class="container footer-row">
        <span class="footer-brand">StuHelper</span>
        <nav class="footer-links" :aria-label="t('nav.products')">
          <RouterLink v-for="link in productLinks" :key="link.product" :to="link.to">
            {{ 'label' in link ? t(link.label) : link.name }}
          </RouterLink>
        </nav>
        <span class="footer-note">{{ t('shell.footer') }}</span>
      </div>
    </footer>
    <nav v-if="!promotional" class="tabbar" :aria-label="t('nav.campusSections')">
      <RouterLink
        v-for="item in tabItems"
        :key="item.path"
        class="tabbar-item"
        :to="destination(item.path)"
        :aria-current="selected === item.path ? 'page' : undefined"
      >
        <component :is="item.meta.icon" aria-hidden="true" />
        <span>{{ t(String(item.meta.tab)) }}</span>
      </RouterLink>
    </nav>
  </div>
</template>
