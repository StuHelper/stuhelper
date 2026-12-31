<script setup lang="ts">
import FavoriteButton from '../favorites/FavoriteButton.vue'
import { PenLine, Scale } from 'lucide-vue-next'
import { useCapabilities } from '@stuhelper/vue-core'
import StatisticsPanel from './StatisticsPanel.vue'
import TeacherNotesPanel from './TeacherNotesPanel.vue'
import CourseOfferingsPanel from './CourseOfferingsPanel.vue'
import TeacherHomepagePanel from './TeacherHomepagePanel.vue'
import ReviewEditor from './ReviewEditor.vue'
import ReviewFeed from './ReviewFeed.vue'
import { useCompareStore, useRecordCourseVisit } from '../compare/state'
import type { Draft, Review } from './api'
import { TabsContent } from 'reka-ui'
import { hue } from '../../shared/hue'
import RelatedSubjectsPanel from './RelatedSubjectsPanel.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import { withFilters } from '../../shared/pageFilters'
import AsyncState from '../../shared/ui/AsyncState.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import SubjectNotFound from './SubjectNotFound.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import { useDetail } from './api'
import { subjectPath } from './paths'
import { useAccess } from '../account/access'

const route = useRoute()
const router = useRouter()
const kind = route.meta.kind === 'course' ? 'course' : 'teacher'
const { t } = useI18n()
const { recent, menus } = useAccess()
const format = useFormat()
const code = ref(String(route.params.code))
const {
  data: entryData,
  entry: subject,
  course,
  teacher,
  related,
  error,
  refetch,
} = useDetail(kind, () => code.value)
const entryError = computed(() => errorCode(error.value))
const entryStatus = computed(() => (error.value ? 'error' : entryData.value ? 'ready' : 'loading'))
const category = computed(() =>
  entryData.value && 'category' in entryData.value ? entryData.value.category : undefined,
)
const nature = computed(() =>
  entryData.value && 'nature' in entryData.value ? entryData.value.nature : undefined,
)
const credits = computed(() => course.value?.credits ?? undefined)
const biography = computed(() => teacher.value?.bio || course.value?.description)
const { has } = useCapabilities()
const canReadReviews = computed(() => has('reviews'))
const compare = useCompareStore()
const recordVisit = useRecordCourseVisit()
let lastVisitedKey = ''
watch(
  () => [entryData.value?.school.slug, course.value?.short_code] as const,
  ([schoolSlug, shortCode]) => {
    if (kind !== 'course' || !schoolSlug || !shortCode) return
    const key = `${schoolSlug}:${shortCode}`
    if (key === lastVisitedKey) return
    lastVisitedKey = key
    recordVisit.mutate({ school: schoolSlug, short_code: shortCode })
  },
  { immediate: true },
)
const relatedTab = kind === 'course' ? 'teachers' : 'courses'
const tabs = computed(() => [
  ...(canReadReviews.value
    ? kind === 'course'
      ? [{ value: 'reviews', label: t('academic.subject.courseReviews') }]
      : [
          { value: 'teaching', label: t('academic.subject.teacherCourseReviews') },
          { value: 'mentor', label: t('academic.subject.mentorReviews') },
        ]
    : []),
  { value: relatedTab, label: t(kind === 'course' ? 'browse.instructors' : 'browse.taughtCourses') },
])
const tab = computed({
  get: () => tabs.value.find((item) => item.value === route.query.tab)?.value ?? tabs.value[0]!.value,
  set: (value: string) => {
    void router.replace({
      query: {
        ...route.query,
        tab: value === tabs.value[0]?.value ? undefined : value,
        review: undefined,
        reply: undefined,
      },
    })
  },
})
const composing = ref(false)
const draft = ref<Draft>()
const published = ref('')
const pinnedReview = computed(() =>
  typeof route.query.review === 'string' ? route.query.review : undefined,
)
const focusReply = computed(() =>
  typeof route.query.reply === 'string' ? route.query.reply : undefined,
)
watch(
  () => [route.params.code, route.query.write, canReadReviews.value],
  ([next, write], previous) => {
    if (next !== previous?.[0]) {
      composing.value = false
      draft.value = undefined
      published.value = ''
    }
    if (write === '1' && route.meta.kind === kind && canReadReviews.value) {
      composing.value = true
      void router.replace({ query: { ...route.query, write: undefined } })
    }
  },
  { immediate: true },
)
function submitted(review: Review) {
  published.value = t(
    review.state === 'published' ? 'academic.editor.published' : 'academic.editor.pending',
  )
  composing.value = false
  draft.value = undefined
  void router.replace({ query: {
    ...route.query, tab: kind === 'course' ? undefined : 'mentor',
    term: undefined, teacher: undefined, course: undefined, reply: undefined,
    review: review.state === 'published' ? review.short_code : undefined,
  } })
}
// Additional actions require both a registered implementation and an enabled capability.
const resources = computed(() => menus.value.find(({ path }) => path === '/resources'))
const actions = computed(() =>
  menus.value.filter(
    ({ meta }) =>
      meta.subject === kind &&
      meta.capability &&
      ['reviews', 'favorites', 'resources', 'compare', 'teacher-homepage'].includes(meta.capability),
  ),
)

// Keep the original query and its redirect receipt on a canonical replacement.
watch(
  () => route.params.code,
  (next) => {
    if (next && next !== subject.value?.short_code) code.value = String(next)
  },
)
watch(
  subject,
  (value) => {
    if (!value) return
    const path = subjectPath(kind, value)
    recent.value = [
      { path, school: entryData.value!.school.slug, title: value.name, kind } as const,
      ...recent.value.filter((item) => item.path !== path),
    ].slice(0, 6)
    if (entryData.value?.redirected_from === code.value && route.path !== path) {
      void router.replace({ path, query: route.query, hash: route.hash })
    }
  },
  { immediate: true },
)
</script>

<template>
  <SubjectNotFound v-if="entryStatus === 'error' && entryError === 'not_found'" :kind="kind" />
  <AsyncState v-else skeleton="detail" :status="entryStatus" :error="entryError" @retry="refetch()">
    <div v-if="entryData && subject" class="stack-lg appear">
      <PageHeader
        class="subject-head"
        :back="kind === 'course' ? '/courses' : '/teachers'"
        :back-label="t(kind === 'course' ? 'nav.courses' : 'nav.teachers')"
        :title="subject.name"
      >
        <p class="muted">
          {{
            [entryData.school.name, entryData.department?.name, teacher?.title]
              .filter(Boolean)
              .join(' · ')
          }}
        </p>
        <template #actions>
          <FavoriteButton :kind="kind" :id="subject.id" />
          <RouterLink
            v-if="canReadReviews && !compare.canAdd(kind) && !compare.has(kind, subject.short_code)"
            class="btn" :to="withFilters('/compare', { kind, school: entryData.school.slug })"
          >{{ t('compare.full') }}</RouterLink>
          <button
            v-else-if="canReadReviews"
            class="btn"
            type="button"
            :aria-pressed="compare.has(kind, subject.short_code)"
            @click="
              compare.toggle({
                kind,
                school: entryData.school.slug,
                short_code: subject.short_code,
                id: subject.id,
                name: subject.name,
              })
            "
          >
            <Scale aria-hidden="true" />
            {{
              compare.has(kind, subject.short_code)
                ? t('compare.added')
                : t('compare.add')
            }}
          </button>
          <RouterLink
            v-for="action in actions"
            :key="action.path"
            class="btn"
            :to="withFilters(action.path, { [kind]: subject.short_code })"
          >
            {{ t(action.meta.title) }}
          </RouterLink>
          <RouterLink
            v-if="course && resources"
            class="btn"
            :to="{ path: resources.path, query: { course_id: course.id, school: entryData.school.slug } }"
          >
            {{ t(resources.meta.title) }}
          </RouterLink>
          <button
            v-if="canReadReviews && !composing"
            class="btn btn-primary write"
            type="button"
            @click="router.replace({ query: { ...route.query, write: '1' } })"
          >
            <PenLine aria-hidden="true" />
            {{ t(kind === 'course' ? 'academic.subject.writeCourse' : 'academic.subject.writeMentor') }}
          </button>
        </template>
      </PageHeader>

      <p v-if="entryData.redirected_from" class="notice notice-success" role="status">
        {{ t('catalog.redirect') }}
      </p>

      <p v-if="published" class="notice notice-success" role="status">{{ published }}</p>
      <div class="subject-layout">
        <div class="stack-lg">
          <ReviewEditor
            v-if="canReadReviews && composing"
            :key="subject.id"
            :kind="draft?.kind ?? (kind === 'course' ? 'course' : 'mentor')"
            :target-kind="draft?.target_kind"
            :parent-id="draft?.parent_id"
            :target-id="subject.id"
            :school-id="entryData.school.slug"
            :draft="draft"
            @submitted="submitted"
            @cancel="composing = false; draft = undefined"
          />
          <template v-else>
            <StatisticsPanel
              v-if="canReadReviews"
              :kind="kind"
              :target-id="subject.id"
              :school-id="entryData.school.slug"
              :name="subject.name"
            />
            <TeacherNotesPanel
              v-if="canReadReviews && course"
              :school="entryData.school.slug"
              :code="course.short_code"
            />
            <CourseOfferingsPanel
              v-if="course"
              :school="entryData.school.slug"
              :course-id="course.id"
              :short-code="course.short_code"
            />
            <TeacherHomepagePanel
              v-if="teacher"
              :school="entryData.school.slug"
              :short-code="teacher.short_code"
            />
            <section class="section">
              <TabBar
                v-model="tab"
                :tabs="tabs"
                :label="t('academic.subject.sections')"
                id-prefix="subject"
              >
                <TabsContent
                  v-for="item in tabs.slice(0, -1)"
                  :key="item.value"
                  :value="item.value"
                  class="tab-panel"
                >
                  <ReviewFeed
                    v-if="tab === item.value"
                    :key="subject.id"
                    :school-id="entryData.school.slug"
                    :target-id="subject.id"
                    :teaching="tab === 'teaching'"
                    :courses="related"
                    :kind="tab === 'mentor' ? 'mentor' : 'course'"
                    :pinned-id="pinnedReview"
                    :focus-reply="focusReply"
                    @resume="draft = $event; composing = true"
                  />
                </TabsContent>
                <TabsContent :value="relatedTab" class="tab-panel stack">
                  <RelatedSubjectsPanel :kind="kind" :items="related" />
                </TabsContent>
              </TabBar>
            </section>
          </template>
        </div>

        <aside class="card stack facts-card">
          <div class="facts-head">
            <h2 class="facts-title">
              {{ t('academic.subject.facts') }}
            </h2>
          </div>
          <dl id="subject-facts" class="facts">
            <div>
              <dt>
                {{
                  t(kind === 'course' ? 'academic.directory.college' : 'academic.directory.department')
                }}
              </dt>
              <dd>
                <RouterLink
                  v-if="course && entryData.department"
                  :to="
                    withFilters('/courses', {
                      school: entryData.school.slug,
                      department: entryData.department.id,
                    })
                  "
                >
                  {{ entryData.department.name }}
                </RouterLink>
                <template v-else>{{ entryData.department?.name || t('common.notProvided') }}</template>
              </dd>
            </div>
            <div v-if="entryData.campus">
              <dt>{{ t('catalog.campus') }}</dt>
              <dd>{{ entryData.campus.name }}</dd>
            </div>
            <div>
              <dt>{{ t('catalog.shortCode') }}</dt>
              <dd class="mono">{{ subject.short_code }}</dd>
            </div>
            <div v-if="teacher?.homepage_url">
              <dt>{{ t('catalog.homepage') }}</dt>
              <dd>
                <a :href="teacher.homepage_url" target="_blank" rel="noopener noreferrer">
                  {{ teacher.homepage_url }}
                </a>
              </dd>
            </div>
            <template v-if="course">
              <div>
                <dt>{{ t('academic.subject.code') }}</dt>
                <dd class="mono">
                  {{ course.course_code || t('common.notProvided') }}
                </dd>
              </div>
              <div>
                <dt>{{ t('academic.subject.creditsLabel') }}</dt>
                <dd>
                  {{
                    credits === undefined ? t('academic.subject.creditsUnknown') : format.number(credits)
                  }}
                </dd>
              </div>
              <div>
                <dt>{{ t('academic.directory.category') }}</dt>
                <dd class="row">
                  <RouterLink
                    v-if="category"
                    :key="category.id"
                    class="tag tag-hue"
                    :style="{ '--hue': hue(category.id) }"
                    :to="
                      withFilters('/courses', { school: entryData.school.slug, category: category.id })
                    "
                  >
                    {{ category.name }}
                  </RouterLink>
                  <span v-if="!category">{{ t('common.notProvided') }}</span>
                </dd>
              </div>
              <div>
                <dt>{{ t('academic.directory.nature') }}</dt>
                <dd class="row">
                  <RouterLink
                    v-if="nature"
                    :key="nature.id"
                    class="tag tag-info"
                    :to="withFilters('/courses', { school: entryData.school.slug, nature: nature.id })"
                  >
                    {{ nature.name }}
                  </RouterLink>
                  <span v-if="!nature">{{ t('common.notProvided') }}</span>
                </dd>
              </div>
            </template>
            <template v-if="course">
              <div v-if="course.english_name">
                <dt>{{ t('academic.subject.englishName') }}</dt>
                <dd>{{ course.english_name }}</dd>
              </div>
              <div v-if="course.former_codes?.length">
                <dt>{{ t('academic.subject.formerCodes') }}</dt>
                <dd class="mono">
                  {{ format.list(course.former_codes) }}
                </dd>
              </div>
              <div v-if="course.former_names?.length">
                <dt>{{ t('academic.subject.formerNames') }}</dt>
                <dd>{{ format.list(course.former_names) }}</dd>
              </div>
              <div v-if="typeof course.hours === 'number'">
                <dt>{{ t('academic.subject.hours') }}</dt>
                <dd>{{ format.number(course.hours) }}</dd>
              </div>
            </template>
            <div v-if="subject.aliases.length">
              <dt>{{ t('academic.subject.aliases') }}</dt>
              <dd>{{ format.list(subject.aliases) }}</dd>
            </div>
          </dl>
          <div v-if="teacher || biography" class="stack-sm">
            <h3>{{ t('academic.subject.biography') }}</h3>
            <p class="prewrap small">
              {{ biography || t('common.notProvided') }}
            </p>
          </div>
          <RouterLink
            v-if="kind === 'teacher'"
            class="btn btn-sm find-courses"
            :to="withFilters('/courses', { school: entryData.school.slug, teacher: subject.short_code })"
          >
            {{ t('academic.subject.findCourses') }}
          </RouterLink>
        </aside>
      </div>
    </div>
  </AsyncState>
</template>
<style scoped>
@media (max-width: 760px) {
  .subject-head :deep(.page-actions .btn.write) { order: -1; flex-basis: 100%; min-height: 44px; font-size: .9375rem; }
  .subject-head, .subject-head :deep(.page-header-main) { min-width: 0; max-width: 100%; }
  .subject-head :deep(.page-actions) { flex-wrap: wrap; width: 100%; min-width: 0; gap: .5rem; }
  .subject-head :deep(.page-actions .btn) { flex: 1 1 auto; min-inline-size: 0; min-height: 40px; padding-block: .25rem; padding-inline: .875rem; font-size: .875rem; overflow-wrap: anywhere; }
}
.subject-layout { display: grid; grid-template-columns:minmax(0,1fr); gap: 1rem; }
.facts-card { order: -1; padding-block: 1rem; }
.facts-card h2 { font-size: .9375rem; color: var(--label-2); }
.facts-card .facts { display: flex; flex-wrap: wrap; gap: .75rem 2.5rem; }
.facts-card .facts > div { flex: 0 1 auto; min-width: 0; }
@media (max-width: 600px) {
  .facts-card { padding-block: .875rem; }
  .facts-card .facts { gap: .5rem 1.5rem; }
}
.find-courses { justify-self: start; }
.facts-head { display: flex; align-items: center; gap: .75rem; min-width: 0; }
.tab-panel { min-width: 0; }
.tab-panel[hidden] { display: none; }
@media (max-width: 760px) {
  .subject-layout { gap: .75rem; }
}
</style>
