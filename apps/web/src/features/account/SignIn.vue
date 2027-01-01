<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { KeyRound } from 'lucide-vue-next'
import {
  AccountForm,
  errorCode,
  oidcLoginUrl,
  useOidcLogin,
  type useSession,
} from '@stuhelper/vue-core'
import { useAccess } from './access'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'

defineProps<{
  localAuth: boolean
  oidc: boolean
  login: ReturnType<typeof useSession>['login']
  returnTo?: string
}>()
const { t } = useI18n()
const { signInOptions } = useAccess()
const oidcStart = useOidcLogin()
</script>
<template>
  <a
    v-if="oidc"
    class="btn btn-primary oidc-login"
    :href="oidcLoginUrl(returnTo)"
    :aria-busy="oidcStart.isPending.value || undefined"
    @click="oidcStart.handleClick($event, returnTo)"
  >
    <KeyRound aria-hidden="true" />
    {{ t('capability.auth.oidc') }}
  </a>
  <ErrorNotice
    v-if="oidcStart.error.value"
    :code="errorCode(oidcStart.error.value)"
    :retryable="false"
  />
  <component
    :is="option.component"
    v-for="option in signInOptions"
    :key="option.id"
    :return-to="returnTo"
  />
  <p v-if="(oidc || signInOptions.length) && localAuth" class="divider">{{ t('capability.auth.local') }}</p>
  <AccountForm
    v-if="localAuth"
    :busy="login.isPending.value"
    :error="login.error.value"
    @login="login.mutate($event)"
    @clear-error="login.reset()"
  />
</template>
<style scoped>
.oidc-login { justify-self: center; max-inline-size: 100%; padding-inline: 1.5rem; overflow-wrap: anywhere; }
</style>
