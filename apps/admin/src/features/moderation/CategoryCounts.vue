<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Space, Tag } from 'ant-design-vue'
import { useFormat, errorKey } from '@stuhelper/vue-core'
import { useQueueSummary, type ModerationScope } from './api'
import { violationCategories, type ViolationCategory } from './violationCategories'

const props = defineProps<{ active: string; scope: ModerationScope; locked: boolean }>()
const emit = defineEmits<{ pick: [category: '' | ViolationCategory] }>()
const { t } = useI18n()
const format = useFormat()
const { data: summary, error, refetch } = useQueueSummary(() => props.scope)
defineExpose({
  reload: refetch,
  kinds: computed(() => summary.value?.kinds ?? []),
  modules: computed(() => summary.value?.modules ?? []),
})
const rows = computed(() => {
  const counts = summary.value?.by_category ?? {}
  return violationCategories
    .filter((code) => counts[code] > 0)
    .map((code) => ({ code, count: counts[code] }))
})
</script>

<template>
  <Card :bordered="false" size="small" :title="t('page.moderation.categorySummary')">
    <p v-if="error" class="text-destructive" role="alert">
      {{ t(errorKey(error)) }}
      <Button type="link" size="small" @click="refetch()">{{ t('page.common.retry') }}</Button>
    </p>
    <p v-else-if="!summary" class="text-muted-foreground text-sm" aria-busy="true">
      {{ t('page.common.loading') }}
    </p>
    <template v-else>
      <p class="text-muted-foreground mb-2 text-sm">
        {{ t('page.moderation.categorySummaryWaiting', { count: format.number(summary.waiting) }) }}
      </p>
      <p v-if="rows.length === 0" class="text-muted-foreground text-sm">
        {{ t('page.moderation.categorySummaryEmpty') }}
      </p>
      <Space v-else wrap>
        <Button
          v-for="row in rows"
          :key="row.code"
          size="small"
          :type="active === row.code ? 'primary' : 'default'"
          :aria-pressed="active === row.code"
          :disabled="locked"
          @click="emit('pick', active === row.code ? '' : row.code)"
        >
          {{ t(`page.moderation.categories.${row.code}`) }}
          <Tag class="ms-1" :bordered="false">{{ format.number(row.count) }}</Tag>
        </Button>
      </Space>
    </template>
  </Card>
</template>
