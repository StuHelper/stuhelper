<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Descriptions, DescriptionsItem, Tag } from 'ant-design-vue'
import { useFormat } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import { stateColor } from '../../shared/ui/state-color'
defineProps<{ entry: components['schemas']['Review'] }>()
const { t } = useI18n()
const format = useFormat()
const dimensions = ['recommendation', 'quality', 'difficulty', 'workload', 'grading'] as const
</script>
<template>
  <Descriptions :column="{ xs: 1, sm: 2 }" size="small" bordered>
    <DescriptionsItem :label="t('page.moderation.contentKind')">
      {{ t(`page.moderation.kind.${entry.kind}`) }}
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.moderation.target')">
      <span class="break-words">{{ entry.target_name }}</span>
    </DescriptionsItem>
    <DescriptionsItem v-if="entry.term_name" :label="t('page.moderation.term')">
      {{ entry.term_name }}
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.common.status')">
      <Tag :color="stateColor(entry.state)">{{ t(`page.moderation.state.${entry.state}`) }}</Tag>
      <Tag v-if="entry.featured" color="green">
        {{ t('page.moderation.featured') }}
      </Tag>
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.moderation.author')">
      {{ !entry.signed ? t('page.moderation.anonymous') : t('page.moderation.signed') }}
      <bdi v-if="entry.signed && entry.author"> · @{{ entry.author.username }}</bdi>
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.common.revision')">
      {{ format.number(entry.revision) }}
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.moderation.publishedAt')">
      {{ entry.published_at ? format.dateTime(entry.published_at) : t('page.common.notProvided') }}
    </DescriptionsItem>
    <DescriptionsItem v-if="entry.kind === 'course'" :label="t('page.moderation.teacher')">
      {{ entry.teacher_names.join(', ') || t('page.moderation.noTeacher') }}
    </DescriptionsItem>
  </Descriptions>

  <section class="rounded border border-border p-4">
    <h3 v-if="entry.title" class="mb-2 text-base font-semibold">
      {{ entry.title }}
    </h3>
    <p class="whitespace-pre-wrap break-words">{{ entry.body }}</p>
    <div v-if="entry.ratings" class="mt-3 flex flex-wrap gap-2">
      <Tag v-for="name in dimensions" :key="name">
        {{ t(`page.moderation.ratings.${name}.label`) }} ·
        {{
          entry.ratings[name]
            ? t(`page.moderation.ratings.${name}.level${entry.ratings[name]}`)
            : t('page.moderation.unrated')
        }}
      </Tag>
    </div>
  </section>
</template>
