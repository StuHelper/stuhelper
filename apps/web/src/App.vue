<script setup lang="ts">
import { watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { LogOut, Moon, Sun, KeyRound } from 'lucide-vue-next'
import {
  AccountForm,
  LanguagePicker,
  ContentGuardSlot,
  useSession,
  useNavigation,
  useTheme,
  oidcLoginUrl,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
import ConsentGate from './ConsentGate.vue'

const { t } = useI18n()
const route = useRoute()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const { menus, current, localAuth, oidc } = useNavigation()
const { theme, toggle } = useTheme()
function currentReturnTo() {
  const base = import.meta.env.BASE_URL.endsWith('/')
    ? import.meta.env.BASE_URL
    : import.meta.env.BASE_URL + '/'
  const url = new URL(route.fullPath.replace(/^\//, ''), location.origin + base)
  return url.pathname + url.search
}
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.title ?? 'common.home')
})
</script>
<template>
  <header class="glass topbar">
    <RouterLink class="brand" to="/">
      <img :src="logo" alt="" width="36" />
      StuHelper
    </RouterLink>
    <nav>
      <RouterLink v-for="item in menus" :key="item.path" :to="item.path">
        {{ t(item.meta.title) }}
      </RouterLink>
    </nav>
    <div class="tools">
      <button
        class="icon"
        data-testid="theme"
        :aria-label="t('common.theme')"
        :aria-pressed="theme === 'dark'"
        @click="toggle"
      >
        <Sun v-if="theme === 'dark'" />
        <Moon v-else />
      </button>
      <LanguagePicker />
      <button
        v-if="principal"
        class="icon"
        :aria-label="t('auth.logout')"
        :title="t('auth.logout')"
        @click="logout.mutate()"
      >
        <LogOut />
      </button>
    </div>
  </header>
  <main>
    <div v-if="logoutUnconfirmed" class="glass notice">
      <p role="alert">{{ t('auth.logoutUnconfirmed') }}</p>
      <button :disabled="logout.isPending.value" @click="logout.mutate()">
        {{ t('auth.retryLogout') }}
      </button>
    </div>
    <ContentGuardSlot>
      <ConsentGate
        v-if="principal?.consent_required && (route.meta.member || route.path === '/')"
      />
      <div v-else-if="route.path === '/' || (route.meta.member && !principal)" class="landing">
        <RouterView v-if="current" />
        <section v-if="!loading" class="glass panel stack signin">
          <template v-if="principal">
            <h2>{{ t('common.welcome', { name: principal.display_name }) }}</h2>
            <RouterLink class="primary" to="/profile">{{ t('profile.title') }}</RouterLink>
          </template>
          <template v-else>
            <h2>{{ t('auth.login') }}</h2>
            <a v-if="oidc" class="primary" :href="oidcLoginUrl(currentReturnTo())">
              <KeyRound :size="18" />
              {{ t('capability.auth.oidc') }}
            </a>
            <p v-if="oidc && localAuth" class="divider">{{ t('capability.auth.local') }}</p>
            <AccountForm
              v-if="localAuth"
              :busy="login.isPending.value"
              :error="login.error.value"
              @login="login.mutate($event)"
            />
          </template>
        </section>
      </div>
      <RouterView v-else-if="current && !loading" />
      <p v-else-if="!loading">{{ t('error.not_found') }}</p>
    </ContentGuardSlot>
  </main>
</template>
