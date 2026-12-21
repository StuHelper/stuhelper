<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Space, Tag } from 'ant-design-vue'
import { useFormat, useErrorText } from '@stuhelper/vue-core'
import { useQueueSummary, type ModerationScope } from './api'
import { violationCategories } from './violationCategories'

const props = defineProps<{ active: string; scope: ModerationScope; locked: boolean }>()
const emit = defineEmits<{ pick: [category: string] }>()
const { t, te } = useI18n()
const format = useFormat()
const { data: summary, error, refetch } = useQueueSummary(() => props.scope)
defineExpose({
  reload: refetch,
  kinds: computed(() => summary.value?.kinds ?? []),
  modules: computed(() => summary.value?.modules ?? []),
})
const rows = computed(() => {
  const counts = summary.value?.by_category ?? {}
  const codes = new Set<string>(violationCategories)
  for (const code of Object.keys(counts)) if (code.trim() && counts[code] > 0) codes.add(code)
  return [...codes]
    .filter((code) => counts[code] > 0)
    .map((code) => ({ code, count: counts[code] }))
})
const errorText = useErrorText()
</script>

<template>
  <Card :bordered="false" size="small" :title="t('page.moderation.categorySummary')">
    <p v-if="error" class="text-destructive" role="alert">
      {{ errorText(error) }}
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
          {{ te('page.moderation.categories.' + row.code) ? t('page.moderation.categories.' + row.code) : row.code }}
          <Tag class="ms-1" :bordered="false">{{ format.number(row.count) }}</Tag>
        </Button>
      </Space>
    </template>
  </Card>
</template>
