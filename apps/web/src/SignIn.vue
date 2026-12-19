<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { KeyRound } from 'lucide-vue-next'
import { AccountForm, oidcLoginUrl, type useSession } from '@stuhelper/vue-core'

defineProps<{
  localAuth: boolean
  oidc: boolean
  login: ReturnType<typeof useSession>['login']
  returnTo?: string
}>()
const { t } = useI18n()
</script>
<template>
  <a v-if="oidc" class="btn btn-primary" :href="oidcLoginUrl(returnTo)">
    <KeyRound aria-hidden="true" />
    {{ t('capability.auth.oidc') }}
  </a>
  <p v-if="oidc && localAuth" class="divider">{{ t('capability.auth.local') }}</p>
  <AccountForm
    v-if="localAuth"
    :busy="login.isPending.value"
    :error="login.error.value"
    @login="login.mutate($event)"
    @clear-error="login.reset()"
  />
</template>
