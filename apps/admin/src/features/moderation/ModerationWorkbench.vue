<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ModerationView from './ModerationView.vue'

const route = useRoute()
const { t } = useI18n()
</script>
<template>
  <AdminPage
    :title="t('page.moderation.queueTitle')"
    :description="t('page.moderation.queueIntro')"
  >
    <template #extra>
      <RouterLink
        class="md:hidden"
        :to="{
          path: '/moderation/triage',
          query: {
            school: route.query.school,
            campus: route.query.campus,
            module: route.query.module,
            group_id: route.query.group_id,
          },
        }"
      >
        {{ t('page.moderation.triageTitle') }}
      </RouterLink>
    </template>
    <ModerationView mode="queue" embedded />
  </AdminPage>
</template>
