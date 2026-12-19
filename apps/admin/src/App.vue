<script setup lang="ts">
import { watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, ConfigProvider } from 'ant-design-vue'
import zh from 'ant-design-vue/es/locale/zh_CN'
import en from 'ant-design-vue/es/locale/en_US'
import {
  useSession,
  useNavigation,
  LanguagePicker,
  AccountForm,
  oidcLoginUrl,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
const { t, locale } = useI18n()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const { menus, current, data, localAuth, oidc } = useNavigation()
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.title ?? 'common.admin')
})
</script>
<template>
  <ConfigProvider :locale="locale === 'zh-CN' ? zh : en">
    <header>
      <strong><img :src="logo" width="36" alt="" /> StuHelper · {{ t('common.admin') }}</strong>
      <LanguagePicker />
      <Button v-if="principal" @click="logout.mutate()">{{ t('auth.logout') }}</Button>
    </header>
    <main v-if="principal">
      <nav>
        <RouterLink v-for="item in menus" :key="item.path" :to="item.path">{{
          t(item.meta.title)
        }}</RouterLink>
      </nav>
      <section v-if="current">
        <h1>{{ t(current.title) }}</h1>
        <RouterView />
      </section>
      <p v-else-if="data">{{ t('error.forbidden') }}</p>
    </main>
    <article v-else-if="!loading" class="signin">
      <h1>{{ t('auth.login') }}</h1>
      <div v-if="logoutUnconfirmed" style="display: grid; gap: 0.5rem; margin-bottom: 1rem">
        <p role="alert" style="color: #ab2845; overflow-wrap: anywhere">
          {{ t('auth.logoutUnconfirmed') }}
        </p>
        <Button :disabled="logout.isPending.value" @click="logout.mutate()">
          {{ t('auth.retryLogout') }}
        </Button>
      </div>
      <a v-if="oidc" :href="oidcLoginUrl()">{{ t('capability.auth.oidc') }}</a>
      <AccountForm
        v-if="localAuth"
        :busy="login.isPending.value"
        :error="login.error.value"
        @login="login.mutate($event)"
      />
    </article>
  </ConfigProvider>
</template>
