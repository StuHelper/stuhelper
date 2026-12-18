<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import {
  AccountForm,
  LanguagePicker,
  ContentGuardSlot,
  useSession,
  useRuntime,
  routeAllowed,
  useCapabilities,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/hxb.svg'
const { t } = useI18n()
const { principal, login, logout, loading } = useSession()
const { routes } = useRuntime()
const route = useRoute()
const { data } = useCapabilities()
</script>
<template>
  <main class="mx-auto max-w-5xl px-5 py-7 sm:px-10">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-xl font-bold tracking-tight">
        <img :src="logo" alt="" width="40" />StuHelper
      </div>
      <LanguagePicker />
    </header>
    <div class="mt-14 grid gap-8 md:mt-28 md:grid-cols-[1.25fr_1fr]">
      <ContentGuardSlot>
        <RouterView
          v-if="
            routes.some(
              (r) => r.path === route.path && routeAllowed(r.meta, principal, data?.enabled ?? []),
            )
          "
        />
      </ContentGuardSlot>
      <section
        class="rounded-3xl border border-slate-200 bg-white p-7 shadow-xl shadow-indigo-100/50"
      >
        <template v-if="principal">
          <h2 class="mb-6 text-2xl font-semibold">
            {{ t('common.welcome', { name: principal.name }) }}
          </h2>
          <button class="cursor-pointer text-indigo-700" @click="logout.mutate()">
            {{ t('auth.logout') }}
          </button>
        </template>
        <template v-else-if="!loading">
          <h2 class="mb-6 text-2xl font-semibold">{{ t('auth.login') }}</h2>
          <AccountForm
            :busy="login.isPending.value"
            :failed="login.isError.value"
            @login="login.mutate($event)"
          />
        </template>
      </section>
    </div>
  </main>
</template>
