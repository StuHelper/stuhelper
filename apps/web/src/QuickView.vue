<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { X } from 'lucide-vue-next'
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import { useScopedQuery } from '@stuhelper/vue-core'
import QueryNotice from './QueryNotice.vue'
import { hue } from './catalog'

const props = defineProps<{
  kind: 'course' | 'teacher'
  code?: string
  name?: string
  note?: string
}>()
const emit = defineEmits<{ close: [] }>()
const { t, n } = useI18n()
const isCourse = computed(() => props.kind === 'course')
const detail = useScopedQuery(
  'catalog-detail',
  async (api) => {
    if (!props.code) return null
    const params = { path: { short_code: props.code } }
    return isCourse.value
      ? (await api().GET('/api/v1/catalog/courses/{short_code}', { params })).data!
      : (await api().GET('/api/v1/catalog/teachers/{short_code}', { params })).data!
  },
  () => (props.code ? [isCourse.value, props.code] : null),
)
const course = computed(() =>
  detail.data.value && 'course' in detail.data.value ? detail.data.value.course : undefined,
)
const teacher = computed(() =>
  detail.data.value && 'teacher' in detail.data.value ? detail.data.value.teacher : undefined,
)
const entry = computed(() => course.value ?? teacher.value)
const title = computed(() => entry.value?.name ?? props.name ?? '')
const subtitle = computed(() => {
  const d = detail.data.value
  if (!d || !entry.value) return props.note ?? ''
  const c = course.value
  const credits =
    c && c.credits !== null ? t('catalog.credits', { credits: n(c.credits) }) : ''
  return [c?.course_code || teacher.value?.title, d.department?.name, credits]
    .filter(Boolean)
    .join(' \u00b7 ')
})
const facts = computed(() => {
  const d = detail.data.value
  if (!d || !entry.value) return []
  const c = course.value
  const category = 'category' in d ? d.category : undefined
  const nature = 'nature' in d ? d.nature : undefined
  return [
    {
      key: isCourse.value ? 'college' : 'teacherDepartment',
      value: d.department?.name,
    },
    { key: 'code', value: c?.course_code, mono: true },
    {
      key: 'creditsLabel',
      value: c && (c.credits === null ? t('catalog.unknown') : n(c.credits)),
    },
    {
      key: 'courseCategory',
      value: category?.name,
      tag: 'hue' as const,
      hue: category ? hue(category.id) : undefined,
    },
    { key: 'nature', value: nature?.name, tag: 'info' as const },
    { key: 'hours', value: c?.hours != null ? n(c.hours) : '' },
    { key: 'campus', value: d.campus?.name },
    { key: 'englishName', value: c?.english_name },
  ].filter((item) => item.value)
})
const related = computed(() => {
  const d = detail.data.value
  if (!d) return []
  return 'teachers' in d ? d.teachers : d.courses
})
const target = computed(() => (isCourse.value ? '/courses/' : '/teachers/') + (props.code ?? ''))
</script>
<template>
  <DialogRoot
    :open="!!code"
    @update:open="
      (open) => {
        if (!open) emit('close')
      }
    "
  >
    <DialogPortal>
      <DialogOverlay class="d-drawer-overlay" />
      <DialogContent class="d-drawer" :aria-describedby="undefined">
        <span class="d-drawer-grabber" aria-hidden="true" />
        <header class="d-drawer-head">
          <div class="stack-sm">
            <DialogTitle as="h2">{{ title }}</DialogTitle>
            <DialogDescription v-if="subtitle" class="subtle">{{ subtitle }}</DialogDescription>
          </div>
          <button
            class="btn btn-icon"
            type="button"
            :aria-label="t('auth.close')"
            @click="emit('close')"
          >
            <X aria-hidden="true" />
          </button>
        </header>
        <div class="d-drawer-body">
          <QueryNotice
            v-if="detail.error.value || detail.isPending.value"
            :error="detail.error.value"
            busy
            @retry="detail.refetch()"
          />
          <template v-else-if="detail.data.value && entry">
            <section class="card stack-sm">
              <h3 class="drawer-section-title">{{ t('catalog.facts') }}</h3>
              <dl class="facts drawer-facts">
                <div v-for="item in facts" :key="item.key">
                  <dt>{{ t('catalog.' + item.key) }}</dt>
                  <dd>
                    <span
                      v-if="item.tag === 'hue'"
                      class="tag tag-hue"
                      :style="{ '--hue': item.hue }"
                      >{{ item.value }}</span
                    >
                    <span v-else-if="item.tag === 'info'" class="tag tag-info">{{
                      item.value
                    }}</span>
                    <span v-else :class="{ mono: item.mono }">{{ item.value }}</span>
                  </dd>
                </div>
              </dl>
            </section>
            <p v-if="course?.description || teacher?.bio" class="muted small prewrap">
              {{ course?.description || teacher?.bio }}
            </p>
            <section v-if="related.length" class="stack-sm">
              <h3 class="d-title">
                {{ t(isCourse ? 'catalog.instructors' : 'catalog.taughtCourses') }}
              </h3>
              <ul class="links">
                <li v-for="item in related" :key="item.id">
                  <RouterLink
                    :to="(isCourse ? '/teachers/' : '/courses/') + item.short_code"
                    @click="emit('close')"
                  >
                    {{ item.name }}
                  </RouterLink>
                </li>
              </ul>
            </section>
          </template>
        </div>
        <footer class="d-drawer-foot">
          <RouterLink v-if="code" class="btn btn-primary" :to="target" @click="emit('close')">
            {{ t('catalog.viewDetails') }}
          </RouterLink>
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
<style scoped>
.drawer-section-title {
  font-size: 0.9375rem;
  color: var(--label-2);
}
.drawer-facts {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem 1.75rem;
}
.drawer-facts > div {
  flex: 0 1 auto;
  min-width: 0;
}
.drawer-facts dt {
  margin-block-end: 0.125rem;
  font-size: 0.8125rem;
  color: var(--label-3);
}
.drawer-facts dd {
  font-size: 0.9375rem;
  font-weight: 500;
}
.links {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 1rem;
  font-size: 0.9375rem;
}
</style>
