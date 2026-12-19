<script setup lang="ts">
import { BookOpen, FolderOpen, ShieldCheck } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useSession, useNavigation } from '@stuhelper/vue-core'
import CampusHome from './CampusHome.vue'
import SignIn from './SignIn.vue'

const { t } = useI18n()
const { principal, login } = useSession()
const { localAuth, oidc } = useNavigation()
const introductions = [
  { key: 'reviews', icon: BookOpen, color: 'var(--c-blue)' },
  { key: 'materials', icon: FolderOpen, color: '#e07e20' },
  { key: 'identity', icon: ShieldCheck, color: 'var(--c-green)' },
]
</script>
<template>
  <CampusHome v-if="principal" :name="principal.display_name || principal.username" />
  <div v-else class="stack-lg">
    <section class="hero">
      <p class="eyebrow">StuHelper · {{ t('nav.campus') }}</p>
      <h1>{{ t('catalog.title') }}</h1>
      <p class="lead">{{ t('catalog.intro') }}</p>
    </section>
    <section class="card access stack">
      <h2>{{ t('auth.login') }}</h2>
      <SignIn :local-auth="localAuth" :oidc="oidc" :login="login" />
    </section>
    <ul class="intro">
      <li v-for="item in introductions" :key="item.key" class="card">
        <span class="icon-tile" :style="{ '--tile': item.color }"
          ><component :is="item.icon" aria-hidden="true"
        /></span>
        <h2>{{ t('catalog.' + item.key) }}</h2>
        <p class="small muted">{{ t('catalog.' + item.key + 'Hint') }}</p>
      </li>
    </ul>
  </div>
</template>
<style scoped>
.hero {
  display: grid;
  gap: 0.75rem;
  padding-block: clamp(1rem, 4vw, 3rem) 0;
}
.hero h1 {
  font-size: clamp(2.25rem, 1.5rem + 3.4vw, 4rem);
  letter-spacing: var(--tracking-title);
}
.lead {
  max-width: 36rem;
  color: var(--label-2);
  font-size: clamp(1.0625rem, 1rem + 0.4vw, 1.3125rem);
  line-height: 1.45;
}
.access {
  width: min(100%, 28rem);
}
.intro {
  display: grid;
  gap: 1rem;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr));
}
.intro li {
  display: grid;
  gap: 0.5rem;
  align-content: start;
}
</style>
