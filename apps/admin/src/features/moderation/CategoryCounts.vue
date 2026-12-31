<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Space, Tag } from 'ant-design-vue'
import { useFormat, useErrorText } from '@stuhelper/vue-core'
import { useQueueSummary, type ModerationScope } from './api'
import { useCategoryLabel, violationCategories } from './violationCategories'

const props = defineProps<{
  active: string
  scope: ModerationScope
  locked: boolean
  deniedError?: unknown
}>()
const emit = defineEmits<{ pick: [category: string] }>()
const { t } = useI18n()
const categoryLabel = useCategoryLabel()
const format = useFormat()
const { data: summary, error, cancellation, isFetching, refetch } = useQueueSummary(() => props.scope)
// Module options cover the entire authorized school and campus, even for a
// deep link into a single module. Share the query when no filter is applied.
const choices = useQueueSummary(() =>
  props.scope.school || props.scope.allSchools ? { ...props.scope, module: undefined, group_id: undefined } : props.scope,
)
async function reload() {
  await Promise.all([
    refetch(),
    (props.scope.school || props.scope.allSchools) && props.scope.module ? choices.refetch() : undefined,
  ])
}
defineExpose({
  reload,
  kinds: computed(() => summary.value?.kinds ?? []),
  modules: computed(() => choices.data.value?.modules ?? []),
})
const failure = computed(
  () =>
    error.value ||
    choices.error.value ||
    (cancellation.value || choices.cancellation.value
      ? (props.deniedError ?? 'forbidden')
      : undefined),
)
const loading = computed(
  () => !summary.value && !failure.value && (isFetching.value || choices.isFetching.value),
)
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
    <p v-if="failure" class="text-destructive" role="alert">
      {{ errorText(failure) }}
      <Button type="link" size="small" @click="reload()">{{ t('page.common.retry') }}</Button>
    </p>
    <p v-else-if="loading" class="text-muted-foreground text-sm" aria-busy="true">
      {{ t('page.common.loading') }}
    </p>
    <template v-else-if="summary">
      <p class="text-muted-foreground mb-2 text-sm">
        {{ scope.school || t('scope.global') }} · {{ scope.campus || t('catalog.allCampuses') }} ·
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
          {{ categoryLabel(row.code) }}
          <Tag class="ms-1" :bordered="false">{{ format.number(row.count) }}</Tag>
        </Button>
      </Space>
    </template>
    <p v-else class="text-muted-foreground text-sm">
      {{ t('page.moderation.categorySummaryEmpty') }}
    </p>
  </Card>
</template>
