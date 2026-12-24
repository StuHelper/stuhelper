<script setup lang="ts">
import { Fingerprint } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useAccess } from './access'
import DeviceSessions from './DeviceSessions.vue'
import AccountClosure from './AccountClosure.vue'
import MeLayout from './MeLayout.vue'
const { t } = useI18n()
const { principal, logout } = useAccess()
</script>

<template>
  <MeLayout :title="t('security.title')">
    <section class="section" aria-labelledby="security-identity">
      <h2 id="security-identity" class="d-title">
        {{ t('nav.account') }}
      </h2>
      <ul class="group">
        <li class="group-row has-icon">
          <span class="icon-tile" style="--tile: var(--c-indigo)">
            <Fingerprint aria-hidden="true" />
          </span>
          <span class="group-body">
            <span class="group-title">{{ t('auth.username') }}</span>
            <bdi dir="ltr">@{{ principal?.username }}</bdi>
          </span>
          <button class="btn btn-sm" type="button" @click="logout.mutate()">
            {{ t('account.menu.signOut') }}
          </button>
        </li>
      </ul>
    </section>

    <DeviceSessions />
    <AccountClosure />
  </MeLayout>
</template>
