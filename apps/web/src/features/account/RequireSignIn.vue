<script setup lang="ts">
import { LockKeyhole } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useAccess } from './access'
import SignIn from './SignIn.vue'

const { t } = useI18n()
const { principal, loading, ready, signInOptions, localAuth, oidc, login, returnTo } = useAccess()
</script>

<template>
  <slot v-if="principal" />
  <div v-else-if="loading || !ready" class="skeleton" aria-busy="true">
    <span class="visually-hidden">{{ t('common.loading') }}</span>
    <span aria-hidden="true" />
    <span aria-hidden="true" />
  </div>
  <section v-else class="card sign-in">
    <span class="sign-in-icon" aria-hidden="true"><LockKeyhole /></span>
    <h2>{{ t('account.signInRequired') }}</h2>
    <p class="muted">{{ t('account.signInHint') }}</p>
    <div v-if="localAuth || oidc || signInOptions.length" class="stack sign-in-body" :class="{ 'with-form': localAuth }">
      <SignIn :local-auth="localAuth" :oidc="oidc" :login="login" :return-to="returnTo" />
    </div>
    <p v-else role="alert">{{ t('error.unauthorized') }}</p>
  </section>
</template>
<style scoped>
.sign-in-body { max-inline-size: 100%; margin-block-start: .375rem; }
.sign-in-body.with-form { inline-size: min(100%, 22rem); text-align: start; }
.sign-in { display: grid; justify-items: center; gap: .75rem; padding-block: clamp(2rem, 6vw, 3.5rem); text-align: center; }
.sign-in-icon { display: grid; place-items: center; width: 60px; height: 60px; border-radius: 50%; background: var(--accent-soft); color: var(--accent); }
.sign-in-icon svg { width: 28px; height: 28px; }
.sign-in .muted { max-width: 28em; }
</style>
