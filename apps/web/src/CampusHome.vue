<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { BookOpen, ChevronRight } from 'lucide-vue-next'
import { useNavigation, useScopedQuery } from '@stuhelper/vue-core'
import { useActiveSchool } from './catalog'
import SchoolPicker from './SchoolPicker.vue'
import SearchField from './SearchField.vue'
import QueryNotice from './QueryNotice.vue'

defineProps<{ name: string }>()
const { t } = useI18n()
const router = useRouter()
const { menus } = useNavigation()
const shortcuts = computed(() => menus.value.filter((item) => item.meta.shortcut))
const colors = ['var(--c-blue)', 'var(--c-purple)', '#e07e20', 'var(--c-green)']
const hour = new Date().getHours()
const greeting =
  hour < 12 ? 'catalog.goodMorning' : hour < 18 ? 'catalog.goodAfternoon' : 'catalog.goodEvening'
const text = ref('')
const { school, schools } = useActiveSchool()
const recent = useScopedQuery(
  'recent-courses',
  async (api) => {
    if (!school.value) return []
    const params = {
      path: { school: school.value.slug },
      query: { limit: 5, sort: 'recent' as const },
    }
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!.items
  },
  () => school.value?.slug,
)
function target(path: string) {
  return {
    path,
    query: { school: ['/courses', '/teachers'].includes(path) ? school.value?.slug : undefined },
  }
}
function search() {
  if (text.value.trim()) void router.push({ path: '/search', query: { q: text.value.trim() } })
}
</script>
<template>
  <div class="stack-lg">
    <header class="row-between">
      <h1 class="hello">{{ t(greeting, { name }) }}</h1>
      <SchoolPicker v-if="school" :school="school" :options="schools.data.value ?? []" />
      <form role="search" @submit.prevent="search">
        <SearchField
          v-model="text"
          :label="t('catalog.searchLabel')"
          :placeholder="t('catalog.searchPlaceholder')"
        />
      </form>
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
    <section class="stack">
      <div class="row-between">
        <h2 class="row"><BookOpen class="accent" :size="20" />{{ t('catalog.recent') }}</h2>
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
      <ul v-else-if="recent.data.value?.length" class="card flush">
        <li v-for="course in recent.data.value" :key="course.id">
          <RouterLink class="entry" :to="'/courses/' + course.short_code">
            <span class="group-body"
              ><strong>{{ course.name }}</strong>
              <span class="subtle">{{
                [course.course_code, ...course.teachers.map((r) => r.name)]
                  .filter(Boolean)
                  .join(' · ')
              }}</span>
            </span>
            <bdi class="subtle mono">{{ course.short_code }}</bdi><ChevronRight
              class="chevron"
              :size="16"
            />
          </RouterLink>
        </li>
      </ul>
      <p v-else class="card muted">{{ t('catalog.empty') }}</p>
    </section>
  </div>
</template>
<style scoped>
.hello {
  font-size: clamp(1.625rem, 1.3rem + 1.4vw, 2.25rem);
  overflow-wrap: anywhere;
}
form {
  flex: 1 1 18rem;
  max-width: 26rem;
  min-width: 0;
}
.shortcuts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.75rem;
}
.shortcut {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0.75rem;
  border-radius: var(--pill);
  background: var(--surface);
  box-shadow: var(--shadow-card);
  color: var(--label);
  font-size: 0.875rem;
  font-weight: 550;
  transition: transform 0.35s var(--spring);
  overflow-wrap: anywhere;
}
.shortcut:hover {
  text-decoration: none;
  transform: translateY(-2px);
}
.shortcut .icon-tile {
  border-radius: 50%;
}
.accent {
  color: var(--accent);
}
@media (max-width: 760px) {
  .shortcuts {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
