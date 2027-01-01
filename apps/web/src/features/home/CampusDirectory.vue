<script setup lang="ts">
import NextClassDay from '../academic/NextClassDay.vue'
import { useRecentCourses } from '../academic/api'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ChevronRight, Flame } from 'lucide-vue-next'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { hue } from '../../shared/hue'
import { useCapabilities, useFormat, errorCode } from '@stuhelper/vue-core'
import { useAccess } from '../account/access'
import { coursePath } from '../academic/paths'
import { useActiveSchool, useStructure, type Schema } from '../../shared/school'
import { withFilters } from '../../shared/pageFilters'
import SchoolPicker from '../academic/SchoolPicker.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import HomeShortcuts from './HomeShortcuts.vue'

const { t } = useI18n()
const { principal, recent } = useAccess()
const format = useFormat()
const { has } = useCapabilities()
const router = useRouter()
const { school, schools, profile } = useActiveSchool()
const slug = computed(() => school.value?.slug)
const hot = useRecentCourses(slug)
const structure = useStructure(slug)
const departments = computed(() => structure.data.value?.departments.slice(0, 6) ?? [])
const blocked = computed(() => [hot, structure].find((item) =>
  errorCode(item.error.value) === 'eligibility_required' || errorCode(item.error.value) === 'forbidden',
))
function retryDirectory() {
  void hot.refetch()
  void structure.refetch()
}
const query = ref('')
const greeting = computed(() => {
  const name = principal.value?.display_name || t('browse.studentFallback')
  const hour = new Date().getHours()
  return t(
    hour < 6
      ? 'browse.lateNight'
      : hour < 12
        ? 'browse.goodMorning'
        : hour < 18
          ? 'browse.goodAfternoon'
          : 'browse.goodEvening',
    { name },
  )
})
const hotDetail = (row: Schema['CourseItem']) =>
  [
    row.course_code,
    row.credits === null
      ? ''
      : t('academic.subject.credits', { credits: format.value.number(row.credits) }),
  ]
    .filter(Boolean)
    .join(' · ')
const kindLabel = (kind: string) => t(kind === 'course' ? 'nav.courses' : 'nav.teachers')
function search() {
  void router.push(withFilters('/courses', { school: slug.value, q: query.value.trim() }))
}
</script>

<template>
  <div class="stack-lg">
    <header class="top">
      <h1 class="hello">
        {{ greeting }}
      </h1>
      <SchoolPicker
        :school="school"
        :options="schools.data.value ?? []"
        :unavailable="schools.isError.value"
        @retry="schools.refetch()"
      />
      <form
        v-if="!has('search') && has('catalog')"
        class="home-search"
        role="search"
        @submit.prevent="search"
      >
        <SearchField v-model="query" :aria-label="t('nav.courses')" :placeholder="t('nav.courses')" />
      </form>
    </header>

    <HomeShortcuts :school="slug" />
    <ErrorNotice
      v-if="profile.error.value && !schools.isError.value"
      :code="errorCode(profile.error.value)"
      @retry="profile.refetch()"
    />
    <NextClassDay v-if="principal && slug && school?.my_schedule_enabled && has('catalog')" :school="slug" />

    <ErrorNotice
      v-if="blocked || hot.cancellation.value || structure.cancellation.value"
      :code="blocked ? errorCode(blocked.error.value) : 'forbidden'"
      @retry="retryDirectory"
    />
    <div v-else-if="school || (!schools.isError.value && !profile.isError.value)" class="d-grid">
      <section class="d-span-7 stack" style="order: 1" aria-labelledby="h-hot">
        <div class="row-between">
          <h2 id="h-hot" class="d-title row">
            <Flame class="flame" aria-hidden="true" />
            {{ t('catalog.recent') }}
          </h2>
          <RouterLink
            v-if="has('catalog')"
            class="small"
            :to="withFilters('/courses', { school: slug })"
          >
            {{ t('browse.allCourses') }}
          </RouterLink>
        </div>
        <ol v-if="hot.data.value?.length" class="group appear">
          <li v-for="(row, i) in hot.data.value" :key="row.id">
            <RouterLink class="group-row recent-course" :to="coursePath(row)">
              <span class="rank" :class="{ top: i < 3 }">{{ format.number(i + 1) }}</span>
              <span class="group-body">
                <span class="group-title truncate">{{ row.name }}</span>
                <span class="subtle">{{ hotDetail(row) }}</span>
              </span>
            </RouterLink>
          </li>
        </ol>
        <ErrorNotice
          v-else-if="hot.error.value"
          :code="errorCode(hot.error.value)"
          @retry="hot.refetch()"
        />
        <div
          v-else-if="hot.data.value === undefined || schools.isPending.value || profile.isPending.value"
          class="skeleton block-skeleton"
          aria-busy="true"
        >
          <span class="visually-hidden">{{ t('common.loading') }}</span>
          <span class="block-tall" aria-hidden="true" />
        </div>
        <p v-else class="muted small">
          {{ t('academic.directory.empty') }}
        </p>
      </section>

      <section
        v-if="!recent.length"
        class="d-span-5 stack"
        style="order: 2"
        aria-labelledby="h-departments"
      >
        <div class="row-between">
          <h2 id="h-departments" class="d-title">{{ t('academic.directory.college') }}</h2>
          <RouterLink class="small" :to="withFilters('/courses', { school: slug })">
            {{ t('browse.allCourses') }}
          </RouterLink>
        </div>
        <ErrorNotice
          v-if="structure.error.value"
          :code="errorCode(structure.error.value)"
          @retry="structure.refetch()"
        />
        <div v-else-if="structure.data.value === undefined" class="skeleton"><span aria-hidden="true" /></div>
        <ul v-else-if="departments.length" class="group appear">
          <li v-for="dept in departments" :key="dept.id">
            <RouterLink
              class="group-row"
              :to="withFilters('/courses', { school: slug, department: dept.id })"
            >
              <span class="d-chip-dot" :style="{ '--hue': hue(dept.id) }" aria-hidden="true" />
              <span class="group-body">
                <span class="group-title truncate">{{ dept.name }}</span>
              </span>
              <ChevronRight class="chevron" aria-hidden="true" />
            </RouterLink>
          </li>
        </ul>
        <p v-else class="card muted small">{{ t('academic.directory.empty') }}</p>
      </section>
      <section v-if="recent.length" class="stack d-span-5" style="order: 5" aria-labelledby="h-recent">
        <h2 id="h-recent" class="d-title">
          {{ t('browse.recentlyViewed') }}
        </h2>
        <!-- One list like the other blocks: title, then what kind of page it is. -->
        <ul class="group recent">
          <li v-for="row in recent" :key="row.path">
            <RouterLink class="group-row recent-row" :to="row.path">
              <span class="group-body">
                <span class="group-title truncate">{{ row.title }}</span>
                <span class="subtle">{{ kindLabel(row.kind) }}</span>
              </span>
              <ChevronRight class="chevron" aria-hidden="true" />
            </RouterLink>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>
<style scoped>
/* Keep each block as tall as its content. */
.d-grid { align-items: start; }
.d-grid > section { align-content: start; }
.block-skeleton span.block-tall[aria-hidden] { height: 15rem; }
.top { display: flex; flex-wrap: wrap; align-items: center; gap: .875rem 1rem; }
.hello { font-size: clamp(1.625rem, 1.3rem + 1.4vw, 2.25rem); }
.home-search { display: flex; flex: 0 1 26rem; margin-inline-start: auto; }
.flame { width: 1.125rem; height: 1.125rem; color: var(--c-flame); }
.recent-row { min-height: 52px; padding-block: .5rem; }
/* Phones: greeting and search form one compact title group, blocks sit 12px apart, entries are 40px tall. */
@media (max-width: 760px) {
  .top { gap: .625rem; }
  .hello { font-size: 1.5rem; }
  .home-search { flex: 1 1 100%; }
  .d-grid { gap: .75rem; }
  .d-grid > section.stack { gap: .625rem; }
}
.rank { flex: none; width: 1.25rem; color: var(--label-3); font-weight: 650; font-variant-numeric: tabular-nums; text-align: center; }
.rank.top { color: color-mix(in srgb, var(--c-flame) 72%, var(--label)); }
</style>
