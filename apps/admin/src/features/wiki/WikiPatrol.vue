<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Empty, Select, Space, Tag } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import { useErrorText, useRuntime, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import PatrolReview from './PatrolReview.vue'
type Schema = components['schemas']
const props = defineProps<{ school: string; sections: Schema['ModerationSection'][] }>()
const { principal } = useRuntime()
const { t, locale } = useI18n()
const errorText = useErrorText()
function duration(seconds: number) {
  seconds = Math.max(0, seconds)
  const [scale, unit]: [number, string] = seconds >= 86400 ? [86400, 'day'] : seconds >= 3600 ? [3600, 'hour']
    : seconds >= 60 ? [60, 'minute'] : [1, 'second']
  return new Intl.NumberFormat(locale.value, { style: 'unit', unit, unitDisplay: 'long' })
    .format(Math.floor(seconds / scale))
}
const section = ref('')
const campus = ref('')
const active = ref('')
const schools = useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data!)
const grants = computed(
  () =>
    principal.value?.grants.filter(
      (g) =>
        g.permission === 'wiki.moderate' &&
        (g.school === '*' || g.school === props.school) &&
        (g.module === '*' || g.module === 'wiki'),
    ) ?? [],
)
const boards = computed(() =>
  props.sections.filter(
    (s) =>
      principal.value?.is_super_admin ||
      grants.value.some((g) =>
        (!campus.value || g.campus === '*' || g.campus === campus.value) &&
        (g.group_id === '*' || g.group_id === 'wiki.' + s.id)),
  ),
)
const campuses = computed(
  () =>
    schools.data.value
      ?.find((s) => s.slug === props.school)
      ?.campuses.filter(
        (c) =>
          principal.value?.is_super_admin ||
          grants.value.some(
            (g) =>
              (g.campus === '*' || g.campus === c.slug) &&
              (!section.value || g.group_id === '*' || g.group_id === 'wiki.' + section.value),
          ),
      ) ?? [],
)
function label(id: string) {
  const names = props.sections.find((s) => s.id === id)?.names
  return names?.[locale.value] || names?.['zh-CN'] || id
}
const patrol = useScopedPages<Schema['WikiPatrol']>({
  name: 'admin-wiki-patrol',
  args: () => [props.school, section.value, campus.value],
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/admin/schools/{school}/wiki/patrol', {
        params: {
          path: { school: props.school },
          query: { section_id: section.value || undefined, campus: campus.value || undefined, cursor },
        },
      })
    ).data!,
})
const rows = computed(() => patrol.data.value?.pages.flatMap((page) => page.items) ?? [])
watch(section, () => {
  campus.value = ''
})
watch([section, campus], () => {
  active.value = ''
})
function reload() {
  active.value = ''
  void patrol.refetch()
}
</script>
<template>
  <div class="grid min-w-0 gap-3">
    <Space wrap>
      <Select
        v-model:value="section"
        class="min-w-44"
        :aria-label="t('wiki.section')"
        :options="[
          { value: '', label: t('wiki.section') + ' · ' + t('page.common.all') },
          ...boards.map((b) => ({ value: b.id, label: label(b.id) })),
        ]"
      />
      <Select
        v-model:value="campus"
        class="min-w-44"
        :aria-label="t('catalog.campus')"
        :options="[
          { value: '', label: t('catalog.campus') + ' · ' + t('page.common.all') },
          ...campuses.map((c) => ({ value: c.slug, label: c.name })),
        ]"
      />
    </Space>
    <Alert v-if="patrol.error.value" type="error" :message="errorText(patrol.error.value)" />
    <Space wrap>
      <Tag v-for="s in patrol.data.value?.pages[0]?.sections" :key="s.section_id">
        {{ label(s.section_id) }} ·
        {{ t('wiki.wait', { count: s.pending_count, duration: duration(s.oldest_wait_seconds) }) }}
      </Tag>
    </Space>
    <Empty v-if="!patrol.isFetching.value && !rows.length" />
    <Card v-for="item in rows" :key="item.revision_id" size="small">
      <Space wrap>
        <strong>{{ item.title }} · {{ item.short_code }}</strong>
        <span>{{ label(item.section_id) }} · {{ item.campus || t('wiki.schoolWide') }}</span>
        <Button @click="active = active === item.id ? '' : item.id">{{ t('wiki.compare') }}</Button>
      </Space>
      <PatrolReview
        v-if="active === item.id"
        :key="item.revision_id + item.page_revision"
        :school="school"
        :item="item"
        @changed="reload"
      />
    </Card>
    <Button
      v-if="patrol.hasNextPage.value"
      :loading="patrol.isFetchingNextPage.value"
      @click="patrol.fetchNextPage()"
      >{{ t('page.common.loadMore') }}</Button
    >
  </div>
</template>
