<script setup lang="ts">
import { useVisibleContent } from '../../shared/composables/visibleContent'
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { PenSquare, SlidersHorizontal } from 'lucide-vue-next'
import { useScopedPages, useDebouncedValue, errorCode } from '@stuhelper/vue-core'
import { usePageFilters } from '../../shared/pageFilters'
import { useToast } from '../../shared/ui/toast'
import PageHeader from '../../shared/ui/PageHeader.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import FilterBar from '../../shared/ui/FilterBar.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { useActiveSchool, type Schema } from '../../shared/school'
import SchoolPicker from '../academic/SchoolPicker.vue'
import Composer from './Composer.vue'
import LinkedTarget from './LinkedTarget.vue'
import PostCard from './PostCard.vue'
import { channels, channelLabel, zones, specs, linkedKinds, useMeta, isStub, postPath, type Receipt } from './api'
import './community.css'
const { t } = useI18n()
const router = useRouter(),
  toast = useToast()
const { school, schools, profile } = useActiveSchool()
const slug = computed(() => school.value?.slug ?? '')
const meta = useMeta(() => slug.value)
const composing = ref(false)
const filtersOpen = ref(false)
watch(slug, () => {
  composing.value = false
})
const { values: f, replace } = usePageFilters([
  'campus',
  'zone',
  'channel',
  'q',
  'linked_kind',
  'linked_id',
] as const)
const options = computed(() => specs(meta.data.value, f.value.zone))
const linkedKind = computed(() => linkedKinds(options.value).find((k) => k === f.value.linked_kind) ?? '')
const active = computed(() =>
  Object.entries(f.value)
    .filter(([k, v]) => v && k !== 'linked_id' && (k !== 'linked_kind' || linkedKind.value))
    .map(([key, value]) => ({
      key,
      label:
        key === 'q'
          ? value
          : key === 'campus'
            ? (school.value?.campuses.find((c) => c.slug === value)?.name ?? value)
            : key === 'linked_kind'
              ? t('search.kinds.' + value)
              : t(channelLabel(value, options.value)),
      clear: () =>
        replace(key === 'linked_kind' ? { linked_kind: '', linked_id: '' } : { [key]: '' }),
    })),
)
const extraCount = computed(() => active.value.filter(({ key }) => key !== 'q' && key !== 'zone').length)
const searchQuery = useDebouncedValue(() => f.value.q, {
  resetOn: () => {
    const { campus, zone, channel, linked_kind, linked_id } = f.value
    return [slug.value, campus, zone, channel, linked_kind, linked_id]
  },
})
const requestFilters = computed(() => ({ ...f.value, q: searchQuery.value }))
const feed = useScopedPages<Schema['CommunityPageCommunityPost']>({
  name: 'community-feed',
  enabled: () => !!slug.value && !!meta.data.value,
  args: () => [slug.value, requestFilters.value, options.value],
  load: async (api, cursor) => {
    const { zone, channel, campus, q, linked_id } = requestFilters.value
    return (
      await api().GET('/api/v1/schools/{school}/community/posts', {
        params: {
          path: { school: slug.value },
          query: {
            cursor,
            q: q || undefined,
            campus: campus || undefined,
            zone: zones.find((z) => z === zone),
            channel: channels(zone, meta.data.value).find((k) => k === channel),
            linked_kind: linkedKind.value || undefined,
            linked_id: linkedKind.value && linked_id ? linked_id : undefined,
          },
        },
      })
    ).data!
  },
})
const { isPending, error, refetch, isFetchNextPageError, isFetchingNextPage, fetchNextPage } = feed
const data = useVisibleContent(feed)
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
function saved(result: Receipt) {
  composing.value = false
  toast(t('resources.' + result.state))
  void router.push(result.state === 'pending' ? '/me/posts' : postPath(result.short_code))
}
const failed = computed(() => [meta, schools, profile].find(q => q.error.value))
function retryOptions() {
  void failed.value?.refetch()
}
</script>
<template>
  <div class="community appear">
    <PageHeader :title="t('community.title')">
      <template #actions>
        <div class="community-actions">
          <SchoolPicker v-if="school" :school="school" :options="schools.data.value ?? []" />
          <RouterLink class="btn" to="/me/posts">{{ t('community.mine') }}</RouterLink>
          <button
            v-if="meta.data.value?.posts_enabled"
            class="btn btn-primary"
            @click="composing = true"
          >
            <PenSquare />{{ t('community.new') }}
          </button>
        </div>
      </template>
    </PageHeader>
    <ErrorNotice
      v-if="failed"
      :code="errorCode(failed.error.value)"
      @retry="retryOptions"
    />
    <template v-if="school">
      <div class="tools">
        <ChipScroller :label="t('community.zone')" :active="f.zone">
          <button
            v-for="z in ['', ...zones]"
            :key="z"
            class="d-chip"
            :aria-pressed="f.zone === z"
            @click="replace({ zone: z, channel: '' })"
          >
            {{ t(z ? 'community.' + z : 'common.all') }}
          </button>
        </ChipScroller>
        <SearchField
          :model-value="f.q"
          :aria-label="t('common.search')"
          :placeholder="t('common.search')"
          maxlength="150"
          @update:model-value="replace({ q: $event })"
        />
        <button
          type="button" class="btn filter-toggle" aria-controls="community-filters"
          :aria-expanded="filtersOpen" @click="filtersOpen = !filtersOpen"
        >
          <SlidersHorizontal aria-hidden="true" />{{ t('common.filters') }}
          <span v-if="extraCount" class="tag">{{ extraCount }}</span>
        </button>
      </div>
      <div id="community-filters" class="stack extra-filters" :class="{ expanded: filtersOpen }">
        <AppSelect
          class="select"
          :aria-label="t('catalog.campus')"
          :model-value="f.campus"
          @update:model-value="replace({ campus: $event })"
        >
          <option value="">{{ t('catalog.campus') }} · {{ t('common.all') }}</option>
          <option v-for="c in school.campuses" :key="c.id" :value="c.slug">{{ c.name }}</option>
        </AppSelect>
        <ChipScroller :label="t('community.channel')" :active="f.channel">
          <button
            v-for="k in ['', ...channels(f.zone, meta.data.value)]"
            :key="k"
            class="d-chip"
            :aria-pressed="f.channel === k"
            @click="replace({ channel: k })"
          >
            {{ t(k ? channelLabel(k, options) : 'common.all') }}
          </button>
        </ChipScroller>
        <LinkedTarget
          class="linked-filter"
          :school="slug"
          :options="options"
          :kind="linkedKind"
          :id="linkedKind ? f.linked_id : ''"
          @change="(linked_kind, linked_id) => replace({ linked_kind, linked_id })"
        />
        <FilterBar
          :items="active"
          @clear-all="
            replace({ zone: '', channel: '', campus: '', q: '', linked_kind: '', linked_id: '' })
          "
        />
      </div>
      <PagedState
        v-if="!failed"
        :status="error ? 'error' : isPending ? 'loading' : 'ready'"
        :error="errorCode(error)"
        :count="rows.length"
        :filtered="!!active.length"
        :next="data?.pages.at(-1)?.next_cursor ?? ''"
        :appending="isFetchingNextPage"
        :append-error="isFetchNextPageError"
        @more="fetchNextPage()"
        @retry="refetch()"
      >
        <div class="feed">
          <template v-for="p in rows" :key="p.id">
            <article v-if="isStub(p)" class="card muted">
              {{ t('community.unavailable') }}
            </article>
            <PostCard v-else :post="p" :channel-label="channelLabel(p.channel, options)" :refresh="refetch" />
          </template>
        </div>
      </PagedState>
      <Composer
        v-if="composing"
        :school="slug"
        :campuses="school.campuses"
        :campus="f.campus"
        :zone="f.zone"
        :channel="f.channel"
        @close="composing = false"
        @saved="saved"
      />
    </template>
    <p v-else-if="!schools.isPending.value && !profile.isPending.value">{{ t('common.empty') }}</p>
  </div>
</template>
<style scoped>
.community-actions { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; max-inline-size: 100%; }
.community-actions :deep(.school-picker) { flex: 0 1 auto; }
.community .linked-filter { grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 18rem)); }
.filter-toggle { display: none; }
.extra-filters > .select { max-inline-size: 18rem; }
@media (max-width: 760px) {
  .filter-toggle { display: inline-flex; }
  .extra-filters:not(.expanded) { display: none; }
  .community { gap: .75rem; }
  .community > .tools { display: grid; grid-template-columns: minmax(0, 1fr) auto; }
  .community > .tools > :first-child { grid-column: 1 / -1; }
  .community .linked-filter { grid-template-columns: minmax(0, 1fr); }
  .community-actions :deep(.school-picker) { flex: 1 1 7rem; }
}
</style>
