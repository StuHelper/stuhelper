<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import StatusTag from '../../shared/ui/StatusTag.vue'

const props = defineProps<{
  status?: 'enrolled' | 'not_enrolled' | 'unknown'
  verified?: boolean
}>()
const { t } = useI18n()

const badge = computed(() => {
  if (!props.status) return null
  if (props.status === 'enrolled') {
    return props.verified
      ? { tone: 'success' as const, key: 'academic.enrollment.badge.verified' }
      : { tone: 'info' as const, key: 'academic.enrollment.badge.selfReported' }
  }
  if (props.status === 'not_enrolled') {
    return { tone: 'neutral' as const, key: 'academic.enrollment.badge.notEnrolled' }
  }
  return { tone: 'neutral' as const, key: 'academic.enrollment.badge.unknown' }
})
</script>

<template>
  <StatusTag v-if="badge" :tone="badge.tone" class="enrollment-badge">
    {{ t(badge.key) }}
  </StatusTag>
</template>
