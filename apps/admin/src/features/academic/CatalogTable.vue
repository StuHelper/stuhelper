<script setup lang="ts" generic="T extends Entry | StructureRow">
import { computed } from 'vue'
import { Table, Tag } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import type { Entry, StructureRow } from './api'
const props = defineProps<{ rows: T[]; fields: string[]; busy: boolean }>()
const { t, locale } = useI18n()
const columns = computed(() => [
  ...props.fields.map((key) => ({ key, title: t('catalog.' + key) })),
  { key: 'status', title: t('catalog.status') },
  { key: 'revision', title: t('policies.revision') },
  ...(props.fields.includes('starts_on')
    ? []
    : [{ key: 'updated_at', title: t('catalog.updated') }]),
  { key: 'actions', title: t('common.actions') },
])
const date = computed(
  () => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }),
)
</script>
<template>
  <Table
    :columns="columns"
    :data-source="rows"
    :loading="busy"
    row-key="id"
    size="middle"
    :pagination="false"
    :scroll="{ x: 'max-content' }"
  >
    <template #bodyCell="{ column, record, index }">
      <Tag
        v-if="column.key === 'status'"
        :color="
          record.status === 'active' ? 'green' : record.status === 'merged' ? 'purple' : 'orange'
        "
        >{{ t('catalog.' + record.status) }}</Tag
      >
      <template v-else-if="column.key === 'updated_at'">{{
        date.format(new Date(record.updated_at))
      }}</template>
      <code v-else-if="column.key === 'shortCode'">{{ record.short_code }}</code>
      <template v-else-if="column.key === 'courseCode'">{{ record.course_code || '—' }}</template>
      <template v-else-if="column.key === 'teacherTitle'">{{ record.title || '—' }}</template>
      <template v-else-if="column.key === 'credits'">{{
        record.credits ?? t('catalog.unknown')
      }}</template>
      <template v-else-if="column.key === 'order'">{{ record.sort_order }}</template>
      <template
        v-else-if="
          column.key === 'starts_on' ||
          column.key === 'ends_on' ||
          column.key === 'revision' ||
          column.key === 'slug' ||
          column.key === 'code'
        "
        >{{ record[column.key] || '—' }}</template
      >
      <slot v-else :name="String(column.key)" :record="rows[index]">{{ record.name }}</slot>
    </template>
  </Table>
</template>
