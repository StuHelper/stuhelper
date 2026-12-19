<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { BookOpen, ChevronRight, ExternalLink, GraduationCap, Info } from 'lucide-vue-next'
import { HttpError } from '@stuhelper/client-core'
import { useScopedQuery } from '@stuhelper/vue-core'
import TabBar from './TabBar.vue'
import PageHeader from './PageHeader.vue'
import QueryNotice from './QueryNotice.vue'

const route = useRoute()
const router = useRouter()
const { t, n } = useI18n()
const subject = ref({ course: route.meta.kind === 'course', code: String(route.params.short_code) })
const isCourse = computed(() => subject.value.course)
const code = computed(() => subject.value.code)
const { data, error, isPending, refetch } = useScopedQuery(
  'catalog-detail',
  async (api) => {
    if (!/^[1-9][0-9]{9}$/.test(code.value)) throw new HttpError(404, 'not_found')
    const params = { path: { short_code: code.value } }
    return isCourse.value
      ? (await api().GET('/api/v1/catalog/courses/{short_code}', { params })).data!
      : (await api().GET('/api/v1/catalog/teachers/{short_code}', { params })).data!
  },
  () => [isCourse.value, code.value],
)
const course = computed(() =>
  data.value && 'course' in data.value ? data.value.course : undefined,
)
const teacher = computed(() =>
  data.value && 'teacher' in data.value ? data.value.teacher : undefined,
)
const entry = computed(() => course.value ?? teacher.value)
const canonical = computed(
  () => (isCourse.value ? '/courses/' : '/teachers/') + entry.value?.short_code,
)
// Replacing a merged URL must not fetch the detail again or lose its notice.
watch(
  () => route.path,
  (path) => {
    if (path !== canonical.value && route.params.short_code) {
      subject.value = {
        course: route.meta.kind === 'course',
        code: String(route.params.short_code),
      }
    }
  },
)
watch(
  data,
  (detail) => {
    if (detail?.redirected_from === code.value && route.path !== canonical.value) {
      void router.replace({ path: canonical.value, query: route.query, hash: route.hash })
    }
  },
  { immediate: true },
)
const facts = computed(() => {
  const d = data.value
  if (!d || !entry.value) return []
  const c = course.value
  return [
    ['shortCode', entry.value.short_code],
    ['code', c?.course_code],
    ['englishName', c?.english_name],
    ['creditsLabel', c && (c.credits === null ? t('catalog.unknown') : n(c.credits))],
    ['hours', c?.hours != null ? n(c.hours) : ''],
    ['school', d.school.name],
    ['campus', d.campus?.name],
    ['department', d.department?.name],
    ['courseCategory', 'category' in d ? d.category?.name : ''],
    ['nature', 'nature' in d ? d.nature?.name : ''],
    ['aliases', entry.value.aliases.join(' · ')],
    ['formerCodes', c?.former_codes.join(' · ')],
    ['formerNames', c?.former_names.join(' · ')],
  ].filter(([, value]) => value)
})
const related = computed(() => {
  const detail = data.value
  if (!detail) return []
  return 'teachers' in detail ? detail.teachers : detail.courses
})
const tab = computed(() => (isCourse.value ? 'instructors' : 'taughtCourses'))
</script>
<template>
  <section v-if="error instanceof HttpError && error.status === 404" class="card catalog-empty">
    <h1>{{ t(isCourse ? 'catalog.courseMissing' : 'catalog.teacherMissing') }}</h1>
    <p>{{ t('catalog.missingHint') }}</p>
    <RouterLink class="btn" :to="String(route.meta.parent)">{{
      t(isCourse ? 'catalog.browseCourses' : 'catalog.browseTeachers')
    }}</RouterLink>
  </section>
  <QueryNotice v-else-if="error || isPending" :error="error" busy @retry="refetch()" />
  <div v-else-if="data && entry" class="stack-lg">
    <p v-if="data.redirected_from" class="notice" role="status">
      <Info :size="18" />{{ t('catalog.redirect') }}
    </p>
    <div class="subject-layout">
      <div class="stack-lg">
        <PageHeader
          :eyebrow="[data.school.name, data.department?.name].filter(Boolean).join(' · ')"
          :title="entry.name"
          :description="course?.course_code || teacher?.title"
        >
          <RouterLink
            class="btn btn-sm"
            :to="{ path: String(route.meta.parent), query: { school: data.school.slug } }"
            >{{ t(isCourse ? 'catalog.browseCourses' : 'catalog.browseTeachers') }}</RouterLink
          >
        </PageHeader>
        <section class="card stack">
          <h2>{{ t('catalog.biography') }}</h2>
          <p class="muted prewrap">
            {{ course?.description || teacher?.bio || t('catalog.empty') }}
          </p>
        </section>
        <TabBar
          :tabs="[{ value: tab, label: t('catalog.' + tab) }]"
          :label="t('catalog.sections')"
          :model-value="tab"
        >
          <ul v-if="related.length" class="card flush">
            <li v-for="item in related" :key="item.id">
              <RouterLink
                class="entry"
                :to="(isCourse ? '/teachers/' : '/courses/') + item.short_code"
              >
                <span class="icon-tile"><GraduationCap v-if="isCourse" /><BookOpen v-else /></span>
                <span class="group-body">
                  <strong>{{ item.name }}</strong><span class="subtle">{{
                    'title' in item ? item.title : item.course_code
                  }}</span>
                </span>
                <bdi class="subtle mono">{{ item.short_code }}</bdi>
                <ChevronRight class="chevron" :size="16" />
              </RouterLink>
            </li>
          </ul>
          <p v-else class="card muted">
            {{ t(isCourse ? 'catalog.noTeachers' : 'catalog.noCourses') }}
          </p>
        </TabBar>
      </div>
      <aside class="card facts-card stack">
        <h2>{{ t('catalog.facts') }}</h2>
        <dl class="facts">
          <div v-for="[key, value] in facts" :key="key">
            <dt>{{ t('catalog.' + key) }}</dt>
            <dd>
              <bdi :class="{ mono: key === 'shortCode' }">{{ value }}</bdi>
            </dd>
          </div>
          <div v-if="teacher && /^https?:\/\//.test(teacher.homepage_url)">
            <dt>{{ t('catalog.homepage') }}</dt>
            <dd>
              <a :href="teacher.homepage_url" target="_blank" rel="noopener noreferrer"
                >{{ teacher.homepage_url }} <ExternalLink :size="14"
              /></a>
            </dd>
          </div>
        </dl>
      </aside>
    </div>
  </div>
</template>
<style scoped>
.subject-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(16rem, 26%);
  gap: 1.5rem;
  align-items: start;
}
.facts-card h2 {
  font-size: 0.9375rem;
  color: var(--label-2);
}
.facts {
  display: grid;
  gap: 0.875rem;
  overflow-wrap: anywhere;
}
.facts dt {
  font-size: 0.8125rem;
  color: var(--label-3);
}
.facts dd {
  font-size: 0.9375rem;
  font-weight: 500;
}
.notice {
  background: var(--accent-soft);
  color: var(--accent);
}
@media (max-width: 760px) {
  .subject-layout {
    grid-template-columns: minmax(0, 1fr);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem 2rem;
  }
  .facts > div {
    min-width: 0;
  }
}
</style>
