<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useCategoryLabel } from './violationCategories'
import { useDecisionLabels } from './decisionLabels'
import { Button, Collapse, CollapsePanel, Tag, Timeline, TimelineItem } from 'ant-design-vue'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import LoadState from '../../shared/ui/LoadState.vue'
import { useDecisionHistory } from './api'

const props = defineProps<{ id: string; revision: number }>()
const expanded = ref<string[]>([])
const { t } = useI18n()
const { actionLabel } = useDecisionLabels()
const categoryLabel = useCategoryLabel()
const format = useFormat()
const { data, error, refetch, hasNextPage, isFetchingNextPage, fetchNextPage, isFetchNextPageError } =
  useDecisionHistory(props.id, props.revision, () => expanded.value.includes('history'))
const items = computed(() => data.value?.pages.flatMap((page) => page.items) ?? [])
</script>

<template>
  <Collapse v-model:active-key="expanded" ghost>
    <CollapsePanel key="history" :header="t('page.moderation.objectHistory')">
      <LoadState
        retain-rows
        :status="error ? 'error' : data ? 'ready' : 'loading'"
        :error="error ? errorCode(error) : ''"
        :empty="!items.length"
        @retry="isFetchNextPageError ? fetchNextPage() : refetch()"
      >
        <Timeline class="mt-3">
          <TimelineItem v-for="item in items" :key="item.id">
            <p>
              <code>{{ item.ticket_no }}</code> ·
              {{ t(`page.moderation.taskKind.${item.content_kind}`) }} ·
              {{ actionLabel(item.action, item.content_kind) }} ·
              {{ t('page.common.revisionValue', { value: format.number(item.target_revision) }) }} ·
              {{ format.dateTime(item.created_at) }}
            </p>
            <p class="text-muted-foreground break-words text-sm">
              <Tag v-if="item.category">{{ categoryLabel(item.category) }}</Tag>
              {{ item.reason }}
            </p>
          </TimelineItem>
        </Timeline>
      </LoadState>
      <Button v-if="hasNextPage" :loading="isFetchingNextPage" @click="fetchNextPage()">{{
        t('page.common.loadMore')
      }}</Button>
    </CollapsePanel>
  </Collapse>
</template>
