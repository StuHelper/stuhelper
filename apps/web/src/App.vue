<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Globe, House, UserRound, X } from 'lucide-vue-next'
import {
  DialogRoot,
  DialogTrigger,
  DialogPortal,
  DialogOverlay,
  DialogContent,
  DialogTitle,
  DialogClose,
} from 'reka-ui'
import { LanguagePicker, ContentGuardSlot, useSession, useNavigation } from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
import ConsentGate from './ConsentGate.vue'
import ThemeToggle from './ThemeToggle.vue'
import AccountMenu from './AccountMenu.vue'
import SignIn from './SignIn.vue'

const { t, locale } = useI18n()
const route = useRoute()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const { menus, current, localAuth, oidc, ready } = useNavigation()
const signInOpen = ref(false)
const requiresLogin = computed(() => route.meta.member && !principal.value)
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.title ?? 'common.home')
})
watch([principal, () => route.path], () => {
  signInOpen.value = false
})

const scrolled = ref(false)
const links = ref<HTMLElement>()
const pill = ref<{ left: string; width: string }>()
function measure() {
  const currentLink = links.value?.querySelector<HTMLElement>('[aria-current="page"]')
  // Both offsets use the same physical origin, even when the links run right to left.
  pill.value = currentLink
    ? {
        left: currentLink.offsetLeft + 'px',
        width: currentLink.offsetWidth + 'px',
      }
    : undefined
}
function trackScroll() {
  scrolled.value = window.scrollY > 4
}
let resize: ResizeObserver | undefined
watch([() => route.path, locale, menus], measure, { flush: 'post' })
onMounted(() => {
  measure()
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
  <div class="shell">
    <header class="nav" :class="{ scrolled }">
      <div class="container">
        <div class="nav-bar">
          <RouterLink class="brand" to="/" aria-label="StuHelper">
            <img :src="logo" alt="" width="26" height="26" />
            <span class="brand-name">StuHelper</span>
          </RouterLink>
          <nav ref="links" class="nav-links">
            <span v-if="pill" aria-hidden="true" class="nav-pill" :style="pill" />
            <RouterLink v-for="item in menus" :key="item.path" :to="item.path">
              {{ t(item.meta.title) }}
            </RouterLink>
          </nav>
          <div class="nav-tools">
            <ThemeToggle />
            <span class="locale">
              <Globe aria-hidden="true" />
              <LanguagePicker class="locale-select" />
            </span>
            <AccountMenu v-if="principal" :principal="principal" @logout="logout.mutate()" />
            <DialogRoot v-else-if="!loading && (localAuth || oidc)" v-model:open="signInOpen">
              <DialogTrigger class="btn btn-sm btn-primary" data-testid="sign-in">{{
                t('auth.login')
              }}</DialogTrigger>
              <DialogPortal>
                <DialogOverlay class="sheet-overlay" />
                <DialogContent class="sheet" :aria-describedby="undefined">
                  <span class="sheet-grabber" aria-hidden="true" />
                  <div class="sheet-head">
                    <DialogTitle class="sheet-title">{{ t('auth.login') }}</DialogTitle>
                    <DialogClose class="btn btn-icon btn-ghost" :aria-label="t('auth.close')"
                      ><X
                    /></DialogClose>
                  </div>
                  <SignIn :local-auth="localAuth" :oidc="oidc" :login="login" />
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
          v-if="principal?.consent_required && (route.meta.member || route.path === '/')"
          @logout="logout.mutate()"
        />
        <section
          id="login"
          v-else-if="requiresLogin && !loading && ready"
          class="card stack signin"
        >
          <h1>{{ t('auth.login') }}</h1>
          <SignIn v-if="oidc || localAuth" :local-auth="localAuth" :oidc="oidc" :login="login" />
          <p v-else role="alert">{{ t('error.unauthorized') }}</p>
        </section>
        <RouterView v-else-if="current && !loading" />
        <p v-else-if="!loading && !requiresLogin">{{ t('error.not_found') }}</p>
      </ContentGuardSlot>
    </main>
    <footer class="shell-footer">
      <div class="container footer-row">
        <span class="footer-brand">StuHelper</span>
        <RouterLink v-for="item in menus" :key="item.path" :to="item.path">{{
          t(item.meta.title)
        }}</RouterLink>
      </div>
    </footer>
    <nav class="tabbar">
      <RouterLink v-for="item in menus" :key="item.path" class="tabbar-item" :to="item.path">
        <component :is="item.path === '/' ? House : UserRound" aria-hidden="true" />
        <span>{{ t(item.meta.title) }}</span>
      </RouterLink>
      <RouterLink v-if="!principal && (localAuth || oidc)" class="tabbar-item" to="/profile">
        <UserRound aria-hidden="true" /><span>{{ t('auth.login') }}</span>
      </RouterLink>
    </nav>
  </div>
</template>
