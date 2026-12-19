<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Flame } from 'lucide-vue-next'
import { useNavigation, useScopedQuery } from '@stuhelper/vue-core'
import { hue, useActiveSchool } from './catalog'
import SchoolPicker from './SchoolPicker.vue'
import SearchField from './SearchField.vue'
import QueryNotice from './QueryNotice.vue'

defineProps<{ name: string }>()
const { t, n } = useI18n()
const router = useRouter()
const { menus } = useNavigation()
const shortcuts = computed(() => menus.value.filter((item) => item.meta.shortcut))
const colors = ['var(--c-blue)', 'var(--c-purple)', 'var(--c-orange)', 'var(--c-green)']
const hour = new Date().getHours()
const greeting =
  hour < 12 ? 'catalog.goodMorning' : hour < 18 ? 'catalog.goodAfternoon' : 'catalog.goodEvening'
const text = ref('')
const { school, schools } = useActiveSchool()
const slug = computed(() => school.value?.slug)
const recent = useScopedQuery(
  'recent-courses',
  async (api) => {
    if (!slug.value) return []
    const params = {
      path: { school: slug.value },
      query: { limit: 5, sort: 'recent' as const },
    }
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!.items
  },
  () => slug.value,
)
const structure = useScopedQuery(
  'structure',
  async (api) => {
    if (!slug.value) return null
    return (
      await api().GET('/api/v1/schools/{school}', { params: { path: { school: slug.value } } })
    ).data!
  },
  () => slug.value,
)
const departments = computed(() => structure.data.value?.departments.slice(0, 6) ?? [])
function target(path: string) {
  return {
    path,
    query: { school: ['/courses', '/teachers'].includes(path) ? slug.value : undefined },
  }
}
function search() {
  if (text.value.trim()) void router.push({ path: '/search', query: { q: text.value.trim() } })
}
</script>
<template>
  <div class="stack-lg">
    <header class="top">
      <h1 class="hello">{{ t(greeting, { name }) }}</h1>
      <div class="top-tools">
        <SchoolPicker v-if="school" :school="school" :options="schools.data.value ?? []" />
        <form class="home-search" role="search" @submit.prevent="search">
          <SearchField
            v-model="text"
            :label="t('catalog.searchLabel')"
            :placeholder="t('catalog.searchPlaceholder')"
          />
        </form>
      </div>
    </header>
    <nav class="shortcuts" :aria-label="t('catalog.shortcuts')">
      <RouterLink
        v-for="(item, index) in shortcuts"
        :key="item.path"
        :to="target(item.path)"
        class="shortcut"
      >
        <span class="icon-tile" :style="{ '--tile': colors[index] }"
          ><component :is="item.meta.icon" aria-hidden="true"
        /></span>
        {{ t(String(item.meta.shortcut)) }}
      </RouterLink>
    </nav>
    <div class="d-grid">
      <section class="d-span-7 stack" aria-labelledby="h-recent">
        <div class="row-between">
          <h2 id="h-recent" class="d-title row">
            <Flame class="flame" aria-hidden="true" />{{ t('catalog.recent') }}
          </h2>
          <RouterLink class="small" :to="target('/courses')">{{ t('catalog.viewAll') }}</RouterLink>
        </div>
        <QueryNotice
          v-if="schools.error.value"
          :error="schools.error.value"
          @retry="schools.refetch()"
        />
        <QueryNotice
          v-else-if="recent.error.value || recent.isPending.value || schools.isPending.value"
          busy
          :error="recent.error.value"
          @retry="recent.refetch()"
        />
        <ol v-else-if="recent.data.value?.length" class="group appear">
          <li v-for="(course, index) in recent.data.value" :key="course.id">
            <RouterLink class="group-row recent-course" :to="'/courses/' + course.short_code">
              <span class="rank" :class="{ top: index < 3 }">{{ n(index + 1) }}</span>
              <span class="group-body">
                <span class="group-title truncate">{{ course.name }}</span>
                <span class="subtle">{{
                  [
                    course.course_code,
                    course.credits === null
                      ? ''
                      : t('catalog.credits', { credits: n(course.credits) }),
                    ...course.teachers.map((r) => r.name),
                  ]
                    .filter(Boolean)
                    .join(' \u00b7 ')
                }}</span>
              </span>
              <ChevronRight class="chevron" aria-hidden="true" />
            </RouterLink>
          </li>
        </ol>
        <p v-else class="card muted small">{{ t('catalog.empty') }}</p>
      </section>
      <section class="d-span-5 stack" aria-labelledby="h-departments">
        <div class="row-between">
          <h2 id="h-departments" class="d-title">{{ t('catalog.department') }}</h2>
          <RouterLink class="small" :to="target('/courses')">{{ t('catalog.viewAll') }}</RouterLink>
        </div>
        <QueryNotice
          v-if="structure.error.value || structure.isPending.value"
          busy
          :error="structure.error.value"
          @retry="structure.refetch()"
        />
        <ul v-else-if="departments.length" class="group appear">
          <li v-for="dept in departments" :key="dept.id">
            <RouterLink
              class="group-row"
              :to="{ path: '/courses', query: { school: slug, department: dept.id } }"
            >
              <span class="d-chip-dot" :style="{ '--hue': hue(dept.id) }" aria-hidden="true" />
              <span class="group-body">
                <span class="group-title truncate">{{ dept.name }}</span>
              </span>
              <ChevronRight class="chevron" aria-hidden="true" />
            </RouterLink>
          </li>
        </ul>
        <p v-else class="card muted small">{{ t('catalog.empty') }}</p>
      </section>
    </div>
  </div>
</template>
<style scoped>
.top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.875rem 2rem;
}
.hello {
  font-size: clamp(1.625rem, 1.3rem + 1.4vw, 2.25rem);
  overflow-wrap: anywhere;
}
.top-tools {
  display: flex;
  flex: 0 1 38rem;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.625rem;
  min-width: 0;
}
.home-search {
  display: flex;
  flex: 1 1 18rem;
  min-width: 0;
}
.shortcuts {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin-block: calc(-1 * clamp(0.25rem, 1vw, 0.625rem)) 0;
  padding-block: 2px;
}
.shortcut {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 0.5rem;
  padding: 0.375rem 0.875rem 0.375rem 0.375rem;
  border-radius: var(--pill);
  background: var(--surface);
  box-shadow: var(--shadow-card);
  color: var(--label);
  font-size: 0.875rem;
  font-weight: 500;
  transition: transform 0.35s var(--spring);
}
.shortcut:hover {
  text-decoration: none;
  transform: translateY(-1px);
}
.shortcut .icon-tile {
  width: 26px;
  height: 26px;
  border-radius: 50%;
}
.shortcut .icon-tile svg {
  width: 15px;
  height: 15px;
}
.d-grid {
  align-items: start;
}
.d-grid > section {
  align-content: start;
}
.flame {
  width: 1.125rem;
  height: 1.125rem;
  color: var(--c-flame);
}
.rank {
  flex: none;
  width: 1.25rem;
  color: var(--label-3);
  font-weight: 650;
  font-variant-numeric: tabular-nums;
  text-align: center;
}
.rank.top {
  color: color-mix(in srgb, var(--c-flame) 72%, var(--label));
}
.group-row .d-chip-dot {
  margin-inline-end: 0;
}
@media (max-width: 760px) {
  .top {
    gap: 0.625rem;
  }
  .hello {
    font-size: 1.5rem;
  }
  .top-tools {
    flex: 1 1 100%;
    justify-content: stretch;
  }
  .home-search {
    flex: 1 1 100%;
  }
  .shortcut {
    min-height: 40px;
  }
  .d-grid {
    gap: 0.75rem;
  }
  .d-grid > section.stack {
    gap: 0.625rem;
  }
}
</style>
