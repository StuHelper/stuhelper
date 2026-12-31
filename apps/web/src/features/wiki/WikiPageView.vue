<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessageSquarePlus } from 'lucide-vue-next'
import { errorCode, useCapabilities, useFormat, useNavigation, useScopedQuery } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import FavoriteButton from '../favorites/FavoriteButton.vue'
import QuickModeration from '../moderation/QuickModeration.vue'
import WikiReports from './WikiReports.vue'
import WikiLayout from './WikiLayout.vue'
import WikiAstRenderer from './WikiAstRenderer.vue'
import WikiEntries from './WikiEntries.vue'
import { useDirectory } from './api'
import { wikiPath } from './paths'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { has } = useCapabilities()
const { menus } = useNavigation()
const related = computed(() => menus.value.find(({ meta }) =>
  meta.section === 'wiki' && meta.shortcut && meta.capability && meta.capability !== 'wiki' && has(meta.capability),
))
const format = useFormat()
const directory = useDirectory()
const { school, sections, label, campusName } = directory
const code = computed(() => String(route.params.code))
const article = ref<HTMLElement>()
const detail = useScopedQuery(
  'wiki-page',
  async (api) => (await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}', {
    params: { path: { school: school.value, short_code: code.value } },
  })).data!,
  () => [school.value, code.value],
  // A denied image purges the page too. Do not loop by remounting it automatically.
  { recoverAfterDenial: () => false },
)
const page = computed(() => {
  const value = detail.data.value
  if (!detail.isFetching.value && detail.isSuccess.value && value?.school === school.value && value.short_code === code.value)
    return value
  return undefined
})

watch([page, () => route.params.slug, () => route.hash], async ([value, slug, hash]) => {
  if (!value) return
  if ((slug || '') !== value.revision.slug && route.path !== wikiPath(value.school, value.short_code, value.revision.slug)) {
    await router.replace({
      path: wikiPath(value.school, value.short_code, value.revision.slug),
      query: route.query,
      hash,
    })
    return
  }
  await nextTick()
  if (page.value !== value || route.hash !== hash) return
  scrollToHeading(hash)
}, { immediate: true, flush: 'post' })

function scrollToHeading(hash: string) {
  if (!hash || !page.value?.toc.some((item) => '#' + item.anchor === hash)) return
  const heading = Array.from(article.value?.querySelectorAll('[id]') ?? []).find((el) => el.id === hash.slice(1))
  heading?.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
}
</script>

<template>
  <WikiLayout :directory="directory" :code="code">
    <nav :aria-label="t('wiki.breadcrumbs')" class="row breadcrumbs">
      <RouterLink :to="wikiPath(school)">{{ t('wiki.title') }}</RouterLink>
      <template v-for="parent in page?.breadcrumbs" :key="parent.id">
        <span aria-hidden="true">/</span>
        <RouterLink :to="wikiPath(school, parent.short_code, parent.slug)">{{ parent.title }}</RouterLink>
      </template>
    </nav>
    <AsyncState
      :status="detail.isFetching.value ? 'loading' : page ? 'ready' : 'error'" skeleton="detail"
      :error="detail.error.value ? errorCode(detail.error.value) : 'forbidden'" @retry="detail.refetch()"
    >
      <template v-if="page">
        <PageHeader :title="page.revision.title" :description="page.revision.summary">
          <div class="row-meta">
            <span class="wrap">{{ label(page.section) }}</span>
            <span class="wrap">{{ campusName(page.campus) }}</span>
            <span class="badge">{{ t('wiki.' + page.protection) }}</span>
            <span>{{ t('wiki.version', { version: page.revision.version_no }) }}</span>
            <time class="wrap" :datetime="page.revision.published_at">{{ format.dateTime(page.revision.published_at) }}</time>
          </div>
          <template #actions>
            <RouterLink class="btn btn-sm" :to="wikiPath(school, code) + '/edit'">{{ t('wiki.edit') }}</RouterLink>
            <RouterLink class="btn btn-sm" :to="wikiPath(school, code) + '/history'">{{ t('wiki.history') }}</RouterLink>
            <RouterLink v-if="related" class="btn btn-sm" :to="{ path: related.path, query: { school } }">
              {{ t(related.meta.title) }}
            </RouterLink>
            <WikiReports :key="page.revision.id" :school="school" :page="page" />
            <QuickModeration module="wiki" :target="{ id: page.id, school, short_code: page.short_code, campus: page.campus, section_id: page.section.id, section_name: label(page.section),
              state: 'published', revision: page.revision.version_no }" />
            <FavoriteButton :key="page.id" kind="wiki" :id="page.id" />
            <RouterLink v-if="has('feedback')" class="btn btn-sm" :to="{
              path: '/me/feedback',
              query: { category: 'suggestion', wikiSchool: school, wikiCode: code, wikiVersion: page.revision.version_no },
            }"><MessageSquarePlus />{{ t('wiki.feedback') }}</RouterLink>
          </template>
        </PageHeader>
        <article ref="article" class="card stack-lg">
          <nav v-if="page.toc.length" class="stack-sm toc" :aria-label="t('wiki.toc')">
            <h3>{{ t('wiki.toc') }}</h3>
            <RouterLink
              v-for="heading in page.toc" :key="heading.anchor"
              :style="{ paddingInlineStart: (heading.level - 1) * 0.85 + 'rem' }"
              :to="{ path: route.path, query: route.query, hash: '#' + heading.anchor }"
              :class="{ active: route.hash === '#' + heading.anchor }"
              @click="route.hash === '#' + heading.anchor && scrollToHeading(route.hash)"
            >{{ heading.text }}</RouterLink>
          </nav>
          <WikiAstRenderer :key="page.revision.id" :page="page" @ready="scrollToHeading(route.hash)" />
        </article>
        <WikiEntries :school="school" :backlink-to="code" :sections="sections" />
      </template>
    </AsyncState>
  </WikiLayout>
</template>

<style scoped>
.breadcrumbs, .toc { font-size: .9375rem; overflow-wrap: anywhere; }
.toc { padding-block-end: 1rem; border-block-end: 1px solid var(--separator); }
.toc a { color: var(--label-2); }
.toc .active { color: var(--accent); font-weight: 600; }
@media (min-width: 1200px) {
  article:has(.toc) { display: grid; grid-template-columns: minmax(0, 1fr) minmax(12rem, 22%); align-items: start; }
  .toc { grid-column: 2; grid-row: 1; position: sticky; inset-block-start: calc(var(--nav-height) + 1rem); max-block-size: calc(100dvh - var(--nav-height) - 2rem); overflow-y: auto; }
}
</style>
