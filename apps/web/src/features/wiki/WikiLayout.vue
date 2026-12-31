<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ListTree, ChevronDown } from 'lucide-vue-next'
import { errorCode } from '@stuhelper/vue-core'
import AppSelect from '../../shared/ui/AppSelect.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import WikiTreeNav from './WikiTreeNav.vue'
import { useDirectory } from './api'
import { wikiPath } from './paths'

const props = defineProps<{ directory: ReturnType<typeof useDirectory>; code?: string }>()
const { school, current, schools, sections, campuses, campus, section, tree, branches, label } = props.directory
const { t } = useI18n()
const router = useRouter()
const expanded = ref(false)
watch(() => props.code, () => (expanded.value = false))
</script>

<template>
  <div class="wiki-layout appear">
    <aside class="card stack" :class="{ expanded }">
      <button type="button" class="btn toggle" :aria-expanded="expanded" @click="expanded = !expanded">
        <ListTree />{{ t('wiki.directory') }}<ChevronDown />
      </button>
      <div class="panel-wrap">
        <div class="panel stack">
          <h2 class="row"><ListTree :size="20" />{{ t('wiki.directory') }}</h2>
          <ErrorNotice v-if="schools.error.value" :code="errorCode(schools.error.value)" @retry="schools.refetch()" />
          <div class="stack-sm">
            <AppSelect
              v-if="current"
              class="select"
              :model-value="school"
              :aria-label="t('catalog.school')"
              @update:model-value="router.push(wikiPath($event))"
            >
              <option v-for="s in schools.data.value" :key="s.slug" :value="s.slug">{{ s.name }}</option>
            </AppSelect>
            <AppSelect v-model="campus" class="select" :aria-label="t('catalog.campus')">
              <option value="">{{ t('catalog.allCampuses') }}</option>
              <option v-for="c in campuses" :key="c.slug" :value="c.slug">{{ c.name }}</option>
            </AppSelect>
          </div>
          <ChipScroller :label="t('wiki.section')" :active="section">
            <button class="d-chip" :aria-pressed="!section" @click="section = ''">{{ t('common.all') }}</button>
            <button
              v-for="s in sections" :key="s.id" class="d-chip" :aria-pressed="section === s.id"
              @click="section = s.id"
            >{{ [s.nav_group, label(s)].filter(Boolean).join(' · ') }} ({{ s.page_count }})</button>
          </ChipScroller>
          <AsyncState
            :status="tree.error.value ? 'error' : tree.isFetching.value ? 'loading' : 'ready'"
            :empty="!branches.length"
            :error="errorCode(tree.error.value)"
            @retry="tree.refetch()"
          >
            <nav :aria-label="t('wiki.directory')">
              <WikiTreeNav :branches="branches" :school="school" :current="code" />
            </nav>
          </AsyncState>
        </div>
      </div>
    </aside>
    <div class="stack-lg"><slot /></div>
  </div>
</template>

<style scoped>
.wiki-layout { display: grid; grid-template-columns: minmax(15rem, 26%) minmax(0, 1fr); gap: clamp(1rem, 3vw, 2.5rem); align-items: start; }
aside { position: sticky; top: calc(var(--nav-height) + 1rem); max-height: calc(100dvh - var(--nav-height) - 2rem); overflow: auto; }
.toggle { display: none; }
h2 { font-size: 1.0625rem; }
@media (max-width: 760px) {
  .wiki-layout { grid-template-columns: minmax(0, 1fr); }
  aside { position: static; padding: .5rem; }
  .toggle { display: flex; }
  .panel h2 { display: none; }
  .panel-wrap { display: grid; grid-template-rows: 0fr; visibility: hidden; transition: grid-template-rows .24s var(--ease-out), visibility .24s; }
  .expanded .panel-wrap { grid-template-rows: 1fr; visibility: visible; }
  .panel { min-block-size: 0; overflow: hidden; padding-inline: .5rem; }
}
</style>
