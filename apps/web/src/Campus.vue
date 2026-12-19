<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { BookOpen, FolderOpen, LockKeyhole, ShieldCheck } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { oidcLoginUrl, useSession, useNavigation } from '@stuhelper/vue-core'
import CampusHome from './CampusHome.vue'
import SignIn from './SignIn.vue'

const { t } = useI18n()
const route = useRoute()
const { principal, login } = useSession()
const { localAuth, oidc, ready } = useNavigation()
const pureSso = computed(() => oidc.value && !localAuth.value)
const introductions = [
  { key: 'reviews', icon: BookOpen, color: 'var(--c-blue)' },
  { key: 'materials', icon: FolderOpen, color: 'var(--c-orange)' },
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
    <section v-if="ready && (pureSso || localAuth || oidc)" class="card panel">
      <span class="panel-icon" aria-hidden="true"><LockKeyhole /></span>
      <h2 class="panel-title">{{ t('account.signInRequired') }}</h2>
      <p class="muted panel-text">{{ t('account.signInHint') }}</p>
      <a v-if="pureSso" class="btn btn-primary" :href="oidcLoginUrl(route.fullPath)">
        {{ t('auth.login') }}
      </a>
      <div v-else class="panel-form stack">
        <SignIn :local-auth="localAuth" :oidc="oidc" :login="login" :return-to="route.fullPath" />
      </div>
    </section>
    <ul class="intro">
      <li v-for="item in introductions" :key="item.key" class="card">
        <span class="icon-tile" :style="{ '--tile': item.color }"
          ><component :is="item.icon" aria-hidden="true"
        /></span>
        <h2 class="d-title">{{ t('catalog.' + item.key) }}</h2>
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
.panel {
  display: grid;
  justify-items: center;
  gap: 0.625rem;
  text-align: center;
}
.panel-icon {
  display: grid;
  place-items: center;
  width: 56px;
  height: 56px;
  border-radius: 50%;
  background: var(--accent-soft);
  color: var(--accent);
}
.panel-icon svg {
  width: 26px;
  height: 26px;
}
.panel-title {
  font-size: clamp(1.375rem, 1.2rem + 0.8vw, 1.75rem);
  font-weight: 650;
}
.panel-text {
  max-width: 30em;
}
.panel-form {
  width: min(100%, 24rem);
  margin-block-start: 0.5rem;
  text-align: start;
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
