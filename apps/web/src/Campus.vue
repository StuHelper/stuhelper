<script setup lang="ts">
import { CalendarDays, FolderOpen, MessageSquareText, Scale, UserRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import PageHeader from './PageHeader.vue'

const { t } = useI18n()
const highlights = [
  { key: 'reviews', icon: MessageSquareText },
  { key: 'resources', icon: FolderOpen },
  { key: 'compare', icon: Scale },
  { key: 'schedule', icon: CalendarDays },
] as const
</script>

<template>
  <div class="stack-lg">
    <PageHeader :title="t('portal.campus.name')" :description="t('portal.campus.lead')">
      <RouterLink class="btn btn-sm btn-primary" to="/profile">
        <UserRound aria-hidden="true" />{{ t('profile.title') }}
      </RouterLink>
    </PageHeader>
    <div class="lp-cards four campus-grid">
      <article v-for="item in highlights" :key="item.key" class="lp-card">
        <component :is="item.icon" aria-hidden="true" />
        <b>{{ t(`portal.campus.points.${item.key}.title`) }}</b>
        <p>{{ t(`portal.campus.points.${item.key}.text`) }}</p>
      </article>
    </div>
  </div>
</template>

<style scoped>
.campus-grid {
  margin-block-start: 0;
  --pc: var(--c-blue);
}
</style>
