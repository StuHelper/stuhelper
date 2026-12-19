<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  BookOpenCheck,
  Eye,
  Fingerprint,
  KeyRound,
  ShieldCheck,
  SlidersHorizontal,
  UserRound,
} from 'lucide-vue-next'
import { oidcLoginUrl, useCapabilities, useRuntime } from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
import wordmark from '../../../assets/logo/wordmark.svg'

const { t } = useI18n()
const { principal } = useRuntime()
const { data } = useCapabilities()
const tiles = computed(() => {
  const enabled = data.value?.enabled ?? []
  const user = principal.value
  const entries: {
    capability: string
    to?: string
    href?: string
    title: string
    description: string
    icon: Component
    color: string
  }[] = [
    {
      capability: 'auth',
      to: '/profile',
      title: 'profile.title',
      description: 'profile.description',
      icon: UserRound,
      color: '#2d5bff',
    },
    ...(user
      ? [
          {
            capability: 'auth',
            to: '/profile#privacy',
            title: 'profile.privacy',
            description: 'profile.visibilityHint',
            icon: ShieldCheck,
            color: '#7a4de8',
          },
          {
            capability: 'auth',
            to: '/@' + user.username,
            title: 'profile.public',
            description: 'profile.public',
            icon: Eye,
            color: '#0d9467',
          },
        ]
      : [
          {
            capability: 'auth.oidc',
            href: oidcLoginUrl(),
            title: 'capability.auth.oidc',
            description: 'auth.login',
            icon: Fingerprint,
            color: '#7a4de8',
          },
          {
            capability: 'auth.local',
            to: '/profile#login',
            title: 'capability.auth.local',
            description: 'auth.username',
            icon: KeyRound,
            color: '#0d9467',
          },
        ]),
    {
      capability: 'policies',
      title: 'capability.policies',
      description: 'common.adminService',
      icon: SlidersHorizontal,
      color: '#e0662b',
    },
    {
      capability: 'audit',
      title: 'capability.audit',
      description: 'common.adminService',
      icon: BookOpenCheck,
      color: '#5856d6',
    },
  ]
  return entries.filter((item) => enabled.includes(item.capability))
})
function spotlight(event: PointerEvent) {
  if (event.pointerType !== 'mouse') return
  const tile = event.currentTarget as HTMLElement
  const box = tile.getBoundingClientRect()
  tile.style.setProperty('--mx', event.clientX - box.left + 'px')
  tile.style.setProperty('--my', event.clientY - box.top + 'px')
}
</script>
<template>
  <section class="lp-hero">
    <div class="lp-wordmark">
      <img :src="logo" alt="" width="180" height="180" />
      <h1><img class="lp-name" :src="wordmark" alt="StuHelper" width="2516" height="608" /></h1>
    </div>
    <ul class="lp-tiles" :aria-label="t('common.capabilities')">
      <li
        v-for="(tile, index) in tiles"
        :key="tile.title"
        class="lp-tile"
        :style="{ '--pc': tile.color, '--i': index }"
        @pointermove="spotlight"
      >
        <span class="lp-tile-icon"><component :is="tile.icon" aria-hidden="true" /></span>
        <RouterLink v-if="tile.to" :to="tile.to">
          {{ t(tile.title) }}<ArrowUpRight class="lp-tile-go" aria-hidden="true" />
        </RouterLink>
        <a v-else-if="tile.href" :href="tile.href">
          {{ t(tile.title) }}<ArrowUpRight class="lp-tile-go" aria-hidden="true" />
        </a>
        <b v-else>{{ t(tile.title) }}</b>
        <p v-if="tile.title === 'profile.public'">
          <bdi dir="ltr">@{{ principal?.username }}</bdi>
        </p>
        <p v-else-if="tile.capability === 'auth.local'">
          {{ t('auth.username') }} · {{ t('auth.password') }}
        </p>
        <p v-else>{{ t(tile.description) }}</p>
      </li>
    </ul>
  </section>
</template>
