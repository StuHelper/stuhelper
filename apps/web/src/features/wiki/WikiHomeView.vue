<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { errorCode, useDebouncedValue, useFormat, useRuntime } from '@stuhelper/vue-core'
import PageHeader from '../../shared/ui/PageHeader.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import WikiLayout from './WikiLayout.vue'
import WikiEntries from './WikiEntries.vue'
import { wikiPath } from './paths'
import WikiReports from './WikiReports.vue'
import { useDirectory, useWorkspace, workState } from './api'

const { t } = useI18n()
const router = useRouter()
const format = useFormat()
const directory = useDirectory()
const { school, current, sections, filters, tree, schools } = directory
const { principal } = useRuntime()
const work = useWorkspace(() => school.value)
const q = ref('')
watch(school, () => (q.value = ''), { flush: 'sync' })
const query = useDebouncedValue(() => q.value.trim(), { resetOn: () => school.value })
const blockedError = computed(() => {
  const errors = [tree.error.value, work.error.value]
  return (
    errors.find((err) => errorCode(err) === 'eligibility_required') ??
    tree.error.value ??
    work.error.value
  )
})
function retryAll() {
  if (schools.error.value) void schools.refetch()
  if (tree.error.value || tree.cancellation.value) void tree.refetch()
  if (work.error.value || work.cancellation.value) void work.refetch()
}
</script>

<template>
  <WikiLayout :directory="directory">
    <PageHeader :title="t('wiki.title')" :eyebrow="current?.name">
      <template #actions>
        <AppSelect
          v-if="blockedError && current && (schools.data.value?.length ?? 0) > 1"
          class="select mini"
          :model-value="school"
          :selected-label="current.name"
          :aria-label="t('catalog.school')"
          @update:model-value="router.push(wikiPath($event))"
        >
          <option v-for="s in schools.data.value" :key="s.slug" :value="s.slug">{{ s.name }}</option>
        </AppSelect>
        <RouterLink v-if="work.data.value && work.data.value.edit_mode !== 'read_only' && sections.length && !principal?.closure_effective_at"
          class="btn btn-primary" :to="wikiPath(school) + '/new'">{{ t('wiki.new') }}</RouterLink>
        <WikiReports :key="school" :school="school" />
      </template>
    </PageHeader>
    <ErrorNotice v-if="blockedError" :code="errorCode(blockedError)" @retry="retryAll" />
    <details v-if="work.data.value?.items.length" class="card">
      <summary>{{ t('wiki.mine') }}</summary>
      <ul class="group">
        <li v-for="item in work.data.value.items" :key="item.draft_id || item.submission_id">
          <RouterLink class="group-row" :to="{path: wikiPath(school, item.short_code) + '/edit', query: {proposal: item.submission_id}}">
            <span class="group-body">
              <bdi class="group-title">{{ item.title || item.short_code }}</bdi>
              <span class="group-detail">{{ t(workState(item)) }} · <time :datetime="item.updated_at">{{ format.dateTime(item.updated_at) }}</time></span>
            </span>
          </RouterLink>
        </li>
      </ul>
    </details>
    <template v-if="!blockedError">
      <SearchField v-model="q" :aria-label="t('wiki.search')" :placeholder="t('wiki.search')" maxlength="150" />
      <WikiEntries :school="school" :sections="sections" :filters="filters" :query="query" />
    </template>
  </WikiLayout>
</template>
