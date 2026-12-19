<script setup lang="ts">
import { BookOpen, GraduationCap, UserRound, LockKeyhole } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useAccess } from '../account/access'
import { oidcLoginUrl, useCapabilities } from '@stuhelper/vue-core'
import CampusDirectory from './CampusDirectory.vue'
import HomeShortcuts from './HomeShortcuts.vue'
const { t } = useI18n()
const { principal, oidc, returnTo, localAuth, signInOpen } = useAccess()
const { has } = useCapabilities()
const introductions = [
  {
    title: 'home.entries.courses.title',
    text: 'home.entries.courses.text',
    icon: BookOpen,
    tile: 'var(--c-blue)',
  },
  {
    title: 'home.entries.teachers.title',
    text: 'home.entries.teachers.text',
    icon: GraduationCap,
    tile: 'var(--c-orange)',
  },
  {
    title: 'home.entries.me.title',
    text: 'home.entries.me.text',
    icon: UserRound,
    tile: 'var(--c-green)',
  },
] as const
</script>

<template>
  <div v-if="!principal" class="stack-lg">
    <section class="hero">
      <p class="eyebrow">
        {{ t('home.eyebrow') }}
      </p>
      <h1>{{ t('home.title') }}</h1>
      <p class="lead">
        {{ t('home.description') }}
      </p>
    </section>
    <section class="card panel">
      <span class="panel-icon" aria-hidden="true"><LockKeyhole /></span>
      <h2 class="panel-title">{{ t('account.signInRequired') }}</h2>
      <p class="muted panel-text">{{ t('account.signInHint') }}</p>
      <a v-if="oidc" class="btn btn-primary" :href="oidcLoginUrl(returnTo)">{{ t('account.signIn') }}</a>
      <button v-else-if="localAuth" class="btn btn-primary" @click="signInOpen = true">
        {{ t('account.signIn') }}
      </button>
    </section>
    <ul class="intro">
      <li v-for="item in introductions" :key="item.title" class="card">
        <span class="icon-tile" :style="{ '--tile': item.tile }">
          <component :is="item.icon" aria-hidden="true" />
        </span>
        <h2 class="d-title">
          {{ t(item.title) }}
        </h2>
        <p class="muted small">
          {{ t(item.text) }}
        </p>
      </li>
    </ul>
  </div>

  <div v-else-if="has('catalog')" class="stack-lg">
    <CampusDirectory />
    <div v-if="has('reviews')" class="row">
      <RouterLink class="btn" to="/me/reviews">{{ t('me.reviews') }}</RouterLink>
      <RouterLink class="btn" to="/me/votes">{{ t('search.votes.title') }}</RouterLink>
    </div>
  </div>
  <HomeShortcuts v-else />
</template>
<style scoped>
.hero { display: grid; gap: .75rem; padding-block: clamp(1rem, 4vw, 3rem) 0; }
.eyebrow { color: var(--accent); font-weight: 600; }
.hero h1 { font-size: clamp(2.25rem, 1.5rem + 3.4vw, 4rem); letter-spacing: -.03em; }
.lead { max-width: 36rem; color: var(--label-2); font-size: clamp(1.0625rem, 1rem + .4vw, 1.3125rem); line-height: 1.45; }
.intro { display: grid; gap: 1rem; grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr)); }
.intro li { display: grid; gap: .5rem; align-content: start; }

.panel { display: grid; justify-items: center; gap: .625rem; text-align: center; }
.panel-gate { margin-block-start: clamp(1rem, 6vw, 4rem); padding-block: clamp(2rem, 6vw, 3.5rem); }
.panel-icon { display: grid; place-items: center; width: 56px; height: 56px; border-radius: 50%; background: var(--accent-soft); color: var(--accent); }
.panel-icon svg { width: 26px; height: 26px; }
.panel-title { font-size: clamp(1.375rem, 1.2rem + .8vw, 1.75rem); font-weight: 650; }
.panel-text { max-width: 30em; }
</style>
