<script setup lang="ts">
import AppSelect from '../../shared/ui/AppSelect.vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { errorCode, useFormat, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import TextDiffView from '@stuhelper/vue-core/diff'
import type { Schema } from '../../shared/school'
import PageHeader from '../../shared/ui/PageHeader.vue'
import WikiAstRenderer from './WikiAstRenderer.vue'
import { wikiPath } from './paths'
const { t } = useI18n()
const router = useRouter()
const format = useFormat()
const route = useRoute()
const path = computed(() => ({ school: String(route.params.school), short_code: String(route.params.code) }))
const from = ref('')
const to = ref('')
const revision = computed({
  get: () => typeof route.query.revision === 'string' ? route.query.revision : '',
  set: (id: string) => { void router.replace({ path: route.path, query: { ...route.query, revision: id || undefined }, hash: '' }) },
})
function locate() {
  if (route.hash) document.getElementById(route.hash.slice(1))?.scrollIntoView?.({ block: 'start' })
}
watch(() => route.hash, locate, { flush: 'post' })
watch(
  [() => route.params.school, () => route.params.code],
  () => {
    from.value = to.value = ''
  },
  { flush: 'sync' },
)
const history = useScopedPages<Schema['WikiHistory']>({
  name: 'wiki-history',
  args: () => path.value,
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/history', {
        params: { path: path.value, query: { cursor } },
      })
    ).data!,
})
const rows = computed(() => history.data.value?.pages.flatMap((page) => page.items) ?? [])
const diff = useScopedQuery(
  'wiki-diff',
  async (api) => {
    if (!from.value || !to.value || from.value === to.value || revision.value) return null
    return (
      await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/diff', {
        params: { path: path.value, query: { from: from.value, to: to.value } },
      })
    ).data!
  },
  () => [path.value, from.value, to.value, revision.value],
)
const detail = useScopedQuery(
  'wiki-revision',
  async (api) => {
    if (!revision.value) return null
    return (
      await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}', {
        params: { path: { ...path.value, revision_id: revision.value } },
      })
    ).data!
  },
  () => [path.value, revision.value],
  { recoverAfterDenial: () => false },
)
const error = computed(() => history.error.value || diff.error.value || detail.error.value)
const current = computed(() => !detail.isFetching.value && !error.value && detail.data.value)
</script>
<template>
  <div class="stack-lg">
    <PageHeader
      :title="t('wiki.history')"
      :back="wikiPath(path.school, path.short_code)"
      :back-label="t('wiki.title')"
    />
    <ErrorNotice v-if="error" :code="errorCode(error)" @retry="history.error.value ? history.refetch() : diff.error.value ? diff.refetch() : detail.refetch()" />
    <div v-if="rows.length > 1" class="row">
      <button
        v-if="rows[0].version_no === rows[1].version_no + 1"
        class="btn btn-sm"
        type="button"
        @click="from = rows[1].id; to = rows[0].id; revision = ''"
      >{{ t('wiki.comparePrevious') }}</button>
      <label
        >{{ t('wiki.from') }}
        <AppSelect v-model="from" name="from" class="input" @change="revision = ''">
          <option value="">—</option>
          <option v-for="item in rows" :key="item.id" :value="item.id">
            {{ t('wiki.version', { version: item.version_no }) }}
          </option>
        </AppSelect>
      </label>
      <label
        >{{ t('wiki.to') }}
        <AppSelect v-model="to" name="to" class="input" @change="revision = ''">
          <option value="">—</option>
          <option v-for="item in rows" :key="item.id" :value="item.id">
            {{ t('wiki.version', { version: item.version_no }) }}
          </option>
        </AppSelect>
      </label>
    </div>
    <section v-if="diff.data.value && !diff.isFetching.value && !error && !revision" class="stack-sm">
      <h2>{{ diff.data.value.from.title }} → {{ diff.data.value.to.title }}</h2>
      <TextDiffView :before="diff.data.value.from.markdown" :after="diff.data.value.to.markdown" />
    </section>
    <article v-if="current" class="card">
      <h2>{{ current.title }} · {{ t('wiki.version', { version: current.version_no }) }}</h2>
      <WikiAstRenderer @ready="locate" :page="{ ...current, ...path, revision: current }" />
    </article>
    <ul class="group">
      <li v-for="item in rows" :key="item.id" class="group-row">
        <button class="btn btn-sm" @click="revision = item.id">
          {{ t('wiki.version', { version: item.version_no }) }}
        </button>
        <div class="group-body">
          <strong>{{ item.title }} · {{ item.summary }}</strong>
          <p class="group-detail">
            {{ format.dateTime(item.published_at) }} ·
            {{ item.author?.display_name || t('academic.author.anonymous') }} ·
            {{ t('wiki.origin.' + item.origin) }}
            <bdi v-if="item.added_lines != null">+{{ item.added_lines }} −{{ item.removed_lines }}</bdi>
          </p>
        </div>
      </li>
    </ul>
    <button
      v-if="history.hasNextPage.value"
      class="btn"
      :disabled="history.isFetching.value"
      @click="history.fetchNextPage()"
    >
      {{ t('common.loadMore') }}
    </button>
  </div>
</template>
