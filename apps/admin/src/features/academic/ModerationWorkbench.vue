<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ModerationView from './ModerationView.vue'

const { t } = useI18n()
</script>
<template>
  <AdminPage
    :title="t('page.moderation.queueTitle')"
    :description="t('page.moderation.queueIntro')"
  >
    <ModerationView mode="queue" embedded />
  </AdminPage>
</template>
