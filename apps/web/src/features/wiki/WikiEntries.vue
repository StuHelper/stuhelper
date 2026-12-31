<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useFormat, useScopedPages } from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'
import PagedState from '../../shared/ui/PagedState.vue'
import { wikiPath } from './paths'

const props = defineProps<{
  school: string
  backlinkTo?: string
  query?: string
  filters?: { section_id?: string; campus?: string }
  sections: Schema['WikiSection'][]
}>()
const { t, locale } = useI18n()
const format = useFormat()
const pages = useScopedPages<Schema['WikiEntries'] | Schema['WikiSearchResults']>({
  name: 'wiki-entries',
  args: () => [props.school, props.backlinkTo, props.query, props.filters],
  load: async (api, cursor) => {
    const path = { school: props.school }
    if (props.backlinkTo)
      return (await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/backlinks', {
        params: { path: { ...path, short_code: props.backlinkTo }, query: { cursor } },
      })).data!
    const query = { ...props.filters, cursor }
    if (props.query)
      return (await api().GET('/api/v1/schools/{school}/wiki/search', {
        params: { path, query: { ...query, q: props.query } },
      })).data!
    return (await api().GET('/api/v1/schools/{school}/wiki/recent', { params: { path, query } })).data!
  },
})
const visible = computed(() => pages.isRefetching.value || pages.isRefetchError.value ? undefined : pages.data.value)
const rows = computed(() =>
  visible.value?.pages.flatMap<Schema['WikiEntry'] | Schema['WikiSearchHit']>((p) => p.items) ?? [],
)
function sectionName(id: string) {
  const names = props.sections.find((s) => s.id === id)?.names
  return names?.[locale.value] || names?.['zh-CN']
}
</script>

<template>
  <section class="stack" :aria-label="backlinkTo ? t('wiki.backlinks') : query ? t('search.results') : t('catalog.byRecent')">
    <h2>{{ backlinkTo ? t('wiki.backlinks') : query ? t('search.results') : t('catalog.byRecent') }}</h2>
    <PagedState
      :status="
        pages.error.value || pages.cancellation.value
          ? 'error'
          : !visible && pages.isFetching.value
            ? 'loading'
            : 'ready'
      "
      :error="pages.error.value ? errorCode(pages.error.value) : 'forbidden'" :empty-text="query ? t('search.noMatch') : ''" :filtered="!!query" :count="rows.length"
      :next="visible?.pages.at(-1)?.next_cursor ?? ''"
      :appending="pages.isFetchingNextPage.value"
      :append-error="pages.isFetchNextPageError.value"
      @more="pages.fetchNextPage()" @retry="pages.refetch()"
    >
      <ul class="group">
        <li v-for="entry in rows" :key="entry.id">
          <RouterLink class="group-row" :to="wikiPath(school, entry.short_code, 'slug' in entry ? entry.slug : undefined)">
            <span class="group-body">
              <span class="group-title">{{ entry.title }}</span>
              <span class="group-detail">{{ [
                'section_name' in entry ? entry.section_name : sectionName(entry.section_id),
                'published_at' in entry ? format.dateTime(entry.published_at) : entry.short_code,
              ].filter(Boolean).join(' · ') }}</span>
            </span>
          </RouterLink>
        </li>
      </ul>
    </PagedState>
  </section>
</template>
