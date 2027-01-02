<script setup lang="ts">
import { ConfigProvider, TooltipProvider } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import { direction } from '@stuhelper/i18n'
import { useRoute, useRouter } from 'vue-router'
import { ContentGuardSlot, useRuntime } from '@stuhelper/vue-core'
import {provideFavorites} from './features/favorites/state'
import FavoriteMoveDialog from './features/favorites/FavoriteMoveDialog.vue'
import { provideCompare } from './features/compare/state'
import AppLayout from './app/layout/AppLayout.vue'
import { installPageTransition } from './app/transition'
import { useDirectorySession } from './shared/directoryFilters'
import { provideAccess } from './features/account/access'
import ConsentGate from './features/account/ConsentGate.vue'
import MeLayout from './features/account/MeLayout.vue'
import RequireSignIn from './features/account/RequireSignIn.vue'
import NotFoundView from './features/home/NotFoundView.vue'
import ConfirmHost from './shared/ui/ConfirmHost.vue'
import ToastHost from './shared/ui/ToastHost.vue'

const { locale, t } = useI18n()
const route = useRoute()
const { sessionEpoch } = useRuntime()
const { principal, current, ready, loading, logout } = provideAccess()
const {move}=provideFavorites()
provideCompare()
useDirectorySession()
installPageTransition(useRouter())
</script>

<template>
  <ConfigProvider :dir="direction(locale)">
    <TooltipProvider :delay-duration="250">
      <AppLayout>
        <ContentGuardSlot :key="sessionEpoch">
          <ConsentGate
            v-if="
              principal?.consent_required && !route.meta.consentExempt &&
              (route.meta.member || route.meta.section === 'home' || route.meta.section === 'portal')
            "
            gate
            @logout="logout.mutate()"
          />
          <RequireSignIn v-else-if="route.meta.member && !principal" />
          <RouterView v-else-if="current && !loading" v-slot="{ Component, route: view }">
            <!-- Only list views are retained. Drop all of them on account changes. -->
            <KeepAlive :include="['DirectoryView', 'SearchView']" :max="8">
              <MeLayout
                v-if="view.meta.layout === 'me'"
                :title="t(String(view.meta.title))"
                :require-sign-in="!!view.meta.member"
              >
                <component :is="Component" :key="view.matched.at(-1)?.path" />
              </MeLayout>
              <component v-else :is="Component" :key="view.matched.at(-1)?.path" />
            </KeepAlive>
          </RouterView>
          <NotFoundView v-else-if="ready && !loading" disabled />
        </ContentGuardSlot>
      </AppLayout>
      <ToastHost />
      <ConfirmHost />
      <FavoriteMoveDialog v-if="move" :key="sessionEpoch" />
    </TooltipProvider>
  </ConfigProvider>
</template>
