<script setup lang="ts">
import { computed } from 'vue'
import { Blocks, ChevronRight, Fingerprint } from 'lucide-vue-next'
import { routeAllowed, useCapabilities, useRuntime } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { useAccess } from './access'
import DeviceSessions from './DeviceSessions.vue'
import AccountClosure from './AccountClosure.vue'
import MeLayout from './MeLayout.vue'
const { t } = useI18n()
const { principal, logout } = useAccess()
const { extensions, routes } = useRuntime()
const { data } = useCapabilities()
const sections = computed(() => extensions.flatMap((ext) => ext.securitySections ?? []).flatMap((item) => {
  const route = routes.find(({ path }) => path === item.to)
  return route && routeAllowed(route.meta, principal.value, data.value?.enabled ?? [])
    ? [{ ...item, group: item.group ?? 'login', label: item.label ?? route.meta.title }]
    : []
}))
const loginSections = computed(() => sections.value.filter((item) => item.group === 'login'))
const recordSections = computed(() => sections.value.filter((item) => item.group === 'records'))
</script>

<template>
  <MeLayout :title="t('security.title')">
    <section class="section" aria-labelledby="security-identity">
      <h2 id="security-identity" class="d-title">
        {{ t('security.loginBinding') }}
      </h2>
      <ul class="group">
        <li class="group-row has-icon">
          <span class="icon-tile" style="--tile: var(--c-indigo)">
            <Fingerprint aria-hidden="true" />
          </span>
          <span class="group-body">
            <span class="group-title">{{ t('security.accountLabel') }}</span>
            <bdi dir="ltr">@{{ principal?.username }}</bdi>
          </span>
          <button class="btn btn-sm" type="button" @click="logout.mutate()">
            {{ t('account.menu.signOut') }}
          </button>
        </li>
        <li v-for="section in loginSections" :key="section.to">
          <RouterLink class="group-row has-icon" :to="section.to">
            <span class="icon-tile" :style="{ '--tile': section.tile }">
              <component :is="section.icon ?? Blocks" aria-hidden="true" />
            </span>
            <span class="group-body">
              <span class="group-title">{{ t(section.label) }}</span>
              <span v-if="section.detail" class="group-detail">{{ t(section.detail) }}</span>
            </span>
            <ChevronRight class="chevron" aria-hidden="true" />
          </RouterLink>
        </li>
      </ul>
    </section>

    <section v-if="recordSections.length" class="section" aria-labelledby="security-records">
      <h2 id="security-records" class="d-title">
        {{ t('security.records') }}
      </h2>
      <ul class="group">
        <li v-for="section in recordSections" :key="section.to">
          <RouterLink class="group-row has-icon" :to="section.to">
            <span class="icon-tile" :style="{ '--tile': section.tile }">
              <component :is="section.icon ?? Blocks" aria-hidden="true" />
            </span>
            <span class="group-body">
              <span class="group-title">{{ t(section.label) }}</span>
              <span v-if="section.detail" class="group-detail">{{ t(section.detail) }}</span>
            </span>
            <ChevronRight class="chevron" aria-hidden="true" />
          </RouterLink>
        </li>
      </ul>
    </section>

    <DeviceSessions />
    <AccountClosure />
  </MeLayout>
</template>
