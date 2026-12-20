<script setup lang="ts">
import { Bell } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { useUnreadCount } from './api'

const { t, n } = useI18n()
const { data } = useUnreadCount({ poll: true })
const count = computed(() => data.value?.count ?? 0)
</script>

<template>
  <RouterLink
    class="btn btn-icon bell"
    to="/me/notifications"
    :aria-label="count ? t('notifications.unread', { count: n(count) }) : t('notifications.title')"
  >
    <Bell aria-hidden="true" />
    <span v-if="count > 0" class="d-unread" dir="ltr" aria-hidden="true">{{
      count > 99 ? n(99) + '+' : n(count)
    }}</span>
  </RouterLink>
</template>

<style scoped>
.bell {
  position: relative;
  background: transparent;
  color: var(--label-2);
}
.bell:hover {
  background: var(--fill);
  color: var(--label);
}
.bell[aria-current='page'] {
  color: var(--accent);
}
.bell svg {
  width: 19px;
  height: 19px;
}
</style>
