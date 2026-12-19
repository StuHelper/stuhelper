<script setup lang="ts">
import { watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Alert, Button, ConfigProvider, theme as antTheme } from 'ant-design-vue'
import zh from 'ant-design-vue/es/locale/zh_CN'
import en from 'ant-design-vue/es/locale/en_US'
import { LogOut, Moon, Sun } from 'lucide-vue-next'
import {
  useSession,
  useNavigation,
  useTheme,
  LanguagePicker,
  AccountForm,
  oidcLoginUrl,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
import AdminShell from './AdminShell.vue'
const { t, locale } = useI18n()
const route = useRoute()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const { menus, current, localAuth, oidc, ready } = useNavigation()
const { theme, toggle } = useTheme()
function currentReturnTo() {
  const base = import.meta.env.BASE_URL.endsWith('/')
    ? import.meta.env.BASE_URL
    : import.meta.env.BASE_URL + '/'
  const url = new URL(route.fullPath.replace(/^\//, ''), location.origin + base)
  return url.pathname + url.search
}
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.title ?? 'common.admin')
})
</script>
<template>
  <ConfigProvider
    :locale="locale === 'zh-CN' ? zh : en"
    :theme="{
      algorithm: theme === 'dark' ? antTheme.darkAlgorithm : antTheme.defaultAlgorithm,
      token: { borderRadius: 10 },
    }"
  >
    <AdminShell :menus="menus" :current="current" :ready="ready">
      <template #tools>
        <Button
          type="text"
          data-testid="theme"
          :aria-label="t('common.theme')"
          :aria-pressed="theme === 'dark'"
          @click="toggle"
        >
          <Sun v-if="theme === 'dark'" :size="18" />
          <Moon v-else :size="18" />
        </Button>
        <LanguagePicker />
        <Button v-if="principal" @click="logout.mutate()">
          <LogOut :size="16" />
          {{ t('auth.logout') }}
        </Button>
      </template>
      <article v-if="!loading" class="signin">
        <img width="52" :src="logo" alt="" />
        <h1>{{ t('auth.login') }}</h1>
        <Alert
          v-if="logoutUnconfirmed"
          type="warning"
          show-icon
          :message="t('auth.logoutUnconfirmed')"
        >
          <template #action>
            <Button :disabled="logout.isPending.value" @click="logout.mutate()">
              {{ t('auth.retryLogout') }}
            </Button>
          </template>
        </Alert>
        <Button v-if="oidc" size="large" :href="oidcLoginUrl(currentReturnTo())">
          {{ t('capability.auth.oidc') }}
        </Button>
        <AccountForm
          v-if="localAuth"
          :busy="login.isPending.value"
          :error="login.error.value"
          @login="login.mutate($event)"
        />
      </article>
    </AdminShell>
  </ConfigProvider>
</template>
