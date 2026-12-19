<script setup lang="ts">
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
const tab = ref(kind === 'course' ? 'teachers' : 'courses')
const tabs = computed(() => [
  { value: tab.value, label: t(kind === 'course' ? 'browse.instructors' : 'browse.taughtCourses') },
])
// Additional actions require both a registered implementation and an enabled capability.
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
      { path, title: value.name, kind } as const,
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
        <template v-if="actions.length" #actions>
          <RouterLink
            v-for="action in actions"
            :key="action.path"
            class="btn"
            :to="withFilters(action.path, { [kind]: subject.short_code })"
          >
            {{ t(action.meta.title) }}
          </RouterLink>
        </template>
      </PageHeader>

      <p v-if="entryData.redirected_from" class="notice notice-success" role="status">
        {{ t('catalog.redirect') }}
      </p>

      <div class="subject-layout">
        <div class="stack-lg">
          <section class="section">
            <TabBar
              v-model="tab"
              :tabs="tabs"
              :label="t('academic.subject.sections')"
              id-prefix="subject"
            >
              <TabsContent :value="tab" class="tab-panel stack">
                <RelatedSubjectsPanel :kind="kind" :items="related" />
              </TabsContent>
            </TabBar>
          </section>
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
  .subject-head, .subject-head :deep(.page-header-main) { min-width: 0; max-width: 100%; }
  .subject-head :deep(.page-actions) { flex-wrap: wrap; width: 100%; min-width: 0; gap: .5rem; }
  .subject-head :deep(.page-actions .btn) { flex: 1 1 auto; min-height: 40px; padding-block: .25rem; padding-inline: .875rem; font-size: .875rem; }

}
.subject-layout { display: grid; gap: 1rem; }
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
