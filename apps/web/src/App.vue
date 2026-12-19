<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { watchEffect } from 'vue'
import {
  AccountForm,
  LanguagePicker,
  ContentGuardSlot,
  useSession,
  useNavigation,
  oidcLoginUrl,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
const { t } = useI18n()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const { menus, current, localAuth, oidc } = useNavigation()
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.title ?? 'common.home')
})
</script>
<template>
  <main class="mx-auto max-w-5xl px-5 py-7 sm:px-10">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-xl font-bold tracking-tight">
        <img :src="logo" alt="" width="40" />StuHelper
      </div>
      <nav class="flex flex-wrap gap-4">
        <RouterLink
          v-for="item in menus"
          :key="item.path"
          :to="item.path"
          class="text-indigo-700"
          >{{ t(item.meta.title) }}</RouterLink
        >
      </nav>
      <LanguagePicker />
    </header>
    <div class="mt-14 grid gap-8 md:mt-28 md:grid-cols-[1.25fr_1fr]">
      <ContentGuardSlot>
        <RouterView v-if="current" />
      </ContentGuardSlot>
      <section
        class="rounded-3xl border border-slate-200 bg-white p-7 shadow-xl shadow-indigo-100/50"
      >
        <template v-if="principal">
          <h2 class="mb-6 text-2xl font-semibold">
            {{ t('common.welcome', { name: principal.display_name }) }}
          </h2>
          <button class="cursor-pointer text-indigo-700" @click="logout.mutate()">
            {{ t('auth.logout') }}
          </button>
        </template>
        <template v-else-if="!loading">
          <h2 class="mb-6 text-2xl font-semibold">{{ t('auth.login') }}</h2>
          <div v-if="logoutUnconfirmed" class="mb-4 grid gap-2 text-sm">
            <p role="alert" class="break-words text-rose-700">{{ t('auth.logoutUnconfirmed') }}</p>
            <button
              type="button"
              class="w-fit cursor-pointer text-indigo-700 disabled:opacity-50"
              :disabled="logout.isPending.value"
              @click="logout.mutate()"
            >
              {{ t('auth.retryLogout') }}
            </button>
          </div>
          <a v-if="oidc" :href="oidcLoginUrl()">{{ t('capability.auth.oidc') }}</a>
          <AccountForm
            v-if="localAuth"
            :busy="login.isPending.value"
            :error="login.error.value"
            @login="login.mutate($event)"
          />
        </template>
      </section>
    </div>
  </main>
</template>
