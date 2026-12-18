<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { Button, ConfigProvider } from 'ant-design-vue'
import zh from 'ant-design-vue/es/locale/zh_CN'
import en from 'ant-design-vue/es/locale/en_US'
import {
  useSession,
  useRuntime,
  useCapabilities,
  LanguagePicker,
  AccountForm,
  deriveMenus,
  routeAllowed,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/hxb.svg'
const { t, locale } = useI18n()
const { principal, login, logout, loading } = useSession()
const { routes } = useRuntime()
const route = useRoute()
const { data } = useCapabilities()
const caps = computed(() => data.value?.enabled ?? [])
const menus = computed(() => deriveMenus(routes, principal.value, caps.value))
const current = computed(() =>
  routes.find((r) => r.path === route.path && routeAllowed(r.meta, principal.value, caps.value)),
)
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.meta.title ?? 'common.admin')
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
        <h1>{{ t(current.meta.title) }}</h1>
        <RouterView />
      </section>
      <p v-else-if="data">{{ t('error.forbidden') }}</p>
    </main>
    <article v-else-if="!loading" class="signin">
      <h1>{{ t('auth.login') }}</h1>
      <AccountForm
        :busy="login.isPending.value"
        :failed="login.isError.value"
        @login="login.mutate($event)"
      />
    </article>
  </ConfigProvider>
</template>
