<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ExternalLink, Info } from 'lucide-vue-next'
import { HttpError } from '@stuhelper/client-core'
import { useScopedQuery } from '@stuhelper/vue-core'
import ProfileAvatar from './ProfileAvatar.vue'
import PageHeader from './PageHeader.vue'
import QueryNotice from './QueryNotice.vue'
import TabBar from './TabBar.vue'
import { hue } from './catalog'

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
  [data, () => route.path],
  ([detail]) => {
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
  const schoolQuery = { school: d.school.slug }
  const category = 'category' in d ? d.category : undefined
  const nature = 'nature' in d ? d.nature : undefined
  return [
    {
      key: isCourse.value ? 'college' : 'teacherDepartment',
      value: d.department?.name,
      to:
        isCourse.value && d.department
          ? { path: '/courses', query: { ...schoolQuery, department: d.department.id } }
          : undefined,
    },
    { key: 'code', value: c?.course_code, mono: true },
    {
      key: 'creditsLabel',
      value: c && (c.credits === null ? t('catalog.unknown') : n(c.credits)),
    },
    {
      key: 'courseCategory',
      value: category?.name,
      to: category
        ? { path: '/courses', query: { ...schoolQuery, category: category.id } }
        : undefined,
      tag: 'hue' as const,
      hue: category ? hue(category.id) : undefined,
    },
    {
      key: 'nature',
      value: nature?.name,
      to: nature ? { path: '/courses', query: { ...schoolQuery, nature: nature.id } } : undefined,
      tag: 'info' as const,
    },
    { key: 'campus', value: d.campus?.name },
    { key: 'englishName', value: c?.english_name },
    { key: 'formerCodes', value: c?.former_codes.join(' \u00b7 '), mono: true },
    { key: 'formerNames', value: c?.former_names.join(' \u00b7 ') },
    { key: 'hours', value: c?.hours != null ? n(c.hours) : '' },
    { key: 'aliases', value: entry.value.aliases.join(' \u00b7 ') },
  ].filter((item) => item.value)
})
const related = computed(() => {
  const detail = data.value
  if (!detail) return []
  return 'teachers' in detail ? detail.teachers : detail.courses
})
const tab = computed(() => (isCourse.value ? 'instructors' : 'taughtCourses'))
const relatedTabs = computed(() => [{ value: tab.value, label: t('catalog.' + tab.value) }])
function courseSubtitle(item: (typeof related.value)[number]) {
  if (!('course_code' in item)) return ''
  const credits = item.credits === null ? '' : t('catalog.credits', { credits: n(item.credits) })
  return [item.course_code, credits].filter(Boolean).join(' \u00b7 ')
}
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
  <div v-else-if="data && entry" class="stack-lg appear">
    <p v-if="data.redirected_from" class="notice" role="status">
      <Info :size="18" />{{ t('catalog.redirect') }}
    </p>
    <PageHeader
      :back="{ path: String(route.meta.parent), query: { school: data.school.slug } }"
      :back-label="t(isCourse ? 'catalog.courses' : 'catalog.teachers')"
      :title="entry.name"
      :description="
        [data.school.name, data.department?.name, teacher?.title].filter(Boolean).join(' \u00b7 ')
      "
    >
      <div v-if="teacher" class="subject-avatar">
        <ProfileAvatar
          :name="teacher.name"
          :src="/^https?:\/\//.test(teacher.avatar_url) ? teacher.avatar_url : ''"
          :style="{ background: 'linear-gradient(145deg,' + hue(teacher.id) + ',var(--c-blue))' }"
        />
      </div>
    </PageHeader>
    <div class="subject-layout">
      <aside class="card stack facts-card">
        <h2>{{ t('catalog.facts') }}</h2>
        <dl class="facts">
          <div v-for="item in facts" :key="item.key">
            <dt>{{ t('catalog.' + item.key) }}</dt>
            <dd>
              <RouterLink
                v-if="item.to && item.tag === 'hue'"
                class="tag tag-hue"
                :style="{ '--hue': item.hue }"
                :to="item.to"
                >{{ item.value }}</RouterLink
              >
              <RouterLink v-else-if="item.to && item.tag === 'info'" class="tag tag-info" :to="item.to">{{
                item.value
              }}</RouterLink>
              <RouterLink v-else-if="item.to" :to="item.to">{{ item.value }}</RouterLink>
              <span v-else :class="{ mono: item.mono }">{{ item.value }}</span>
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
        <div v-if="!isCourse || course?.description" class="stack-sm">
          <h3>{{ t('catalog.biography') }}</h3>
          <p class="prewrap small muted">
            {{ course?.description || teacher?.bio || t('catalog.empty') }}
          </p>
        </div>
        <RouterLink
          v-if="teacher"
          class="btn btn-sm find-courses"
          :to="{ path: '/courses', query: { school: data.school.slug, teacher: teacher.short_code } }"
        >
          {{ t('catalog.findCourses') }}
        </RouterLink>
      </aside>
      <section class="section">
        <TabBar
          :tabs="relatedTabs"
          :model-value="tab"
          :label="t('catalog.sections')"
          @update:model-value="() => {}"
        >
          <ul v-if="related.length" class="grid related">
            <li v-for="item in related" :key="item.id" class="card stack-sm related-card">
              <div v-if="isCourse && 'avatar_url' in item" class="row related-head">
                <ProfileAvatar
                  class="related-avatar"
                  :name="item.name"
                  :src="/^https?:\/\//.test(item.avatar_url) ? item.avatar_url : ''"
                  :style="{
                    background: 'linear-gradient(145deg,' + hue(item.id) + ',var(--c-blue))',
                  }"
                />
                <div class="group-body">
                  <RouterLink class="card-title" :to="'/teachers/' + item.short_code">{{
                    item.name
                  }}</RouterLink>
                  <span v-if="item.title" class="small muted">{{ item.title }}</span>
                </div>
              </div>
              <template v-else>
                <RouterLink class="card-title" :to="'/courses/' + item.short_code">{{
                  item.name
                }}</RouterLink>
                <span v-if="courseSubtitle(item)" class="small muted">{{
                  courseSubtitle(item)
                }}</span>
              </template>
            </li>
          </ul>
          <p v-else class="card muted small">
            {{ t(isCourse ? 'catalog.noTeachers' : 'catalog.noCourses') }}
          </p>
        </TabBar>
      </section>
    </div>
  </div>
</template>
<style scoped>
.subject-layout {
  display: grid;
  gap: 1rem;
}
.facts-card {
  padding-block: 1rem;
}
.facts-card h2,
.facts-card h3 {
  font-size: 0.9375rem;
  color: var(--label-2);
}
.subject-avatar :deep(.avatar) {
  --avatar: 44px;
}
.facts {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem 2.5rem;
  overflow-wrap: anywhere;
}
.facts > div {
  flex: 0 1 auto;
  min-width: 0;
}
.facts dt {
  margin-block-end: 0.125rem;
  font-size: 0.8125rem;
  color: var(--label-3);
}
.facts dd {
  font-size: 0.9375rem;
  font-weight: 500;
}
.find-courses {
  justify-self: start;
}
.related {
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr));
}
.related-card {
  position: relative;
  align-content: start;
  transition:
    transform 0.35s var(--ease-out),
    box-shadow 0.35s var(--ease-out);
}
.related-card:hover {
  box-shadow: var(--shadow-lift);
  transform: translateY(-2px);
}
.related-card a.card-title::after {
  content: '';
  position: absolute;
  inset: 0;
}
.related-head {
  flex-wrap: nowrap;
  gap: 0.75rem;
}
.related-avatar {
  --avatar: 40px;
}
.notice {
  background: var(--accent-soft);
  color: var(--accent);
}
@media (max-width: 600px) {
  .facts-card {
    padding-block: 0.875rem;
  }
  .facts {
    gap: 0.5rem 1.5rem;
  }
}
</style>
