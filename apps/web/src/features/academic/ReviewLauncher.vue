<script setup lang="ts">
import { PenLine, Search } from 'lucide-vue-next'
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { errorCode, useDebouncedValue } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { useAccess } from '../account/access'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { useActiveSchool, useLauncherSearch } from './api'
import { coursePath, type Addressable } from './paths'
import CourseCardLine from './CourseCardLine.vue'

const props = defineProps<{ variant: 'bar' | 'fab'; secondary?: boolean }>()
const { t } = useI18n()
const router = useRouter()
const searchId = useId()
const open = ref(false)
const query = ref('')
const input = ref<HTMLInputElement>()
const { school } = useActiveSchool()
watch(() => school.value?.slug, () => { query.value = '' }, { flush: 'sync' })
const search = useDebouncedValue(() => query.value.trim(), { resetOn: () => school.value?.slug })
const { recent } = useAccess()
const viewed = computed(() =>
  recent.value
    .filter((row) => row.kind === 'course' && row.school === school.value?.slug)
    .map((row) => ({
      id: row.path,
      name: row.title,
      kind: 'course' as const,
      school: school.value?.slug ?? '',
      short_code: row.path.split('/').at(-1)!,
    })),
)
const matches = useLauncherSearch(
  () => (open.value ? school.value?.slug : undefined),
  () => search.value,
)
const searching = computed(() => query.value.trim() !== search.value || matches.isFetching.value)
const results = computed(() => (searching.value ? [] : (matches.data.value ?? [])))
const searchFailed = matches.isError
function show() {
  open.value = true
  query.value = ''
  setTimeout(() => input.value?.focus(), 60)
}
function close() {
  open.value = false
}
function write(course: Addressable) {
  close()
  void router.push({ path: coursePath(course), query: { write: '1', school: school.value?.slug } })
}
</script>

<template>
  <button
    v-if="props.variant === 'bar'"
    class="btn btn-sm launcher-bar"
    :class="secondary ? 'launcher-secondary' : 'btn-primary'"
    type="button"
    @click="show"
  >
    <PenLine aria-hidden="true" />
    {{ t(secondary ? 'academic.launcher.pick' : 'academic.subject.writeCourse') }}
  </button>
  <button
    v-else
    class="launcher-fab"
    type="button"
    :aria-label="t('academic.subject.writeCourse')"
    @click="show"
  >
    <PenLine aria-hidden="true" />
  </button>

  <SheetDialog :open="open" :title="t('academic.launcher.title')" wide @close="close">
    <div class="launcher">
      <label class="launcher-search" :for="searchId">
        <Search aria-hidden="true" />
        <input
          :id="searchId"
          ref="input"
          v-model="query"
          class="launcher-input"
          type="search" maxlength="128"
          autocomplete="off"
          :placeholder="t('academic.launcher.search')"
          :aria-label="t('academic.launcher.search')"
        />
      </label>

      <!-- Searching replaces recent courses until the field is cleared. -->
      <section
        v-if="query.trim()"
        class="launcher-section"
        :aria-label="t('academic.launcher.results')"
        :aria-busy="searching || undefined"
      >
        <ErrorNotice v-if="searchFailed" :code="errorCode(matches.error.value)" @retry="matches.refetch()" />
        <p v-else-if="!searching && !results.length" class="empty small">
          {{ t('academic.launcher.noResults') }}
        </p>
        <ul class="launcher-list">
          <li v-for="card in results" :key="card.id">
            <button class="launcher-row" type="button" @click="write(card)">
              <CourseCardLine :card="card" />
              <span class="launcher-go">{{ t('academic.launcher.write') }}</span>
            </button>
          </li>
        </ul>
      </section>

      <template v-else>
        <section v-if="viewed.length" class="launcher-section" aria-labelledby="launcher-recent">
          <h3 id="launcher-recent" class="launcher-heading">
            {{ t('academic.launcher.recent') }}
          </h3>
          <ul class="launcher-list">
            <li v-for="card in viewed" :key="card.id">
              <button class="launcher-row" type="button" @click="write(card)">
                <CourseCardLine :card="card" />
                <span class="launcher-go">{{ t('academic.launcher.write') }}</span>
              </button>
            </li>
          </ul>
        </section>
        <RouterLink v-else class="btn" :to="{ path: '/courses', query: { school: school?.slug } }" @click="close">
          {{ t('academic.subject.browseCourses') }}
        </RouterLink>
      </template>
    </div>
  </SheetDialog>
</template>
<style scoped>
.launcher-search:focus-within { outline: 2px solid var(--accent); outline-offset: 2px; }
.launcher-bar { flex: none; }
.launcher-bar svg { width: 15px; height: 15px; }
.launcher-secondary { background: var(--glass-strong); }
.launcher-fab { display: grid; place-items: center; width: var(--review-launcher-size, 52px); height: var(--review-launcher-size, 52px); border: 0; border-radius: 50%; background: var(--button-fill); color: var(--on-accent); box-shadow: 0 8px 24px -6px rgb(0 0 0 / 35%); cursor: pointer; transition: transform .3s var(--spring); }
.launcher-fab:active { transform: scale(.92); }
.launcher-fab svg { width: 22px; height: 22px; }
.launcher { display: grid; gap: 1rem; min-height: min(60vh, 28rem); align-content: start; }
.launcher-search { display: flex; align-items: center; gap: .5rem; padding-inline: .875rem; height: 44px; border-radius: var(--radius); background: var(--fill); }
.launcher-search svg { flex: none; width: 18px; height: 18px; color: var(--label-3); }
.launcher-input { flex: 1; min-width: 0; border: 0; background: transparent; color: var(--label); font: inherit; outline: none; }
.launcher-section { display: grid; gap: .5rem; }
.launcher-heading { margin: 0; font-size: .875rem; font-weight: 600; color: var(--label-2); }
.launcher-list { display: grid; margin: 0; padding: 0; list-style: none; border-radius: var(--radius); background: var(--surface); box-shadow: var(--shadow-card); overflow: hidden; }
.launcher-list li + li { border-block-start: .5px solid var(--separator); }
.launcher-row { display: flex; align-items: center; gap: .75rem; width: 100%; min-height: 52px; padding: .5rem .875rem; border: 0; background: transparent; color: inherit; font: inherit; text-align: start; cursor: pointer; transition: background-color .15s; }
.launcher-row:hover, .launcher-row:focus-visible { background: var(--accent-soft); }
.launcher-go { flex: none; color: var(--accent); font-size: .8125rem; font-weight: 600; }
.launcher-row.done strong { color: var(--label-2); }
</style>
