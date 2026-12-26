<script setup lang="ts">
import FavoriteButton from '../favorites/FavoriteButton.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Files, Download, Plus } from 'lucide-vue-next'
import {
  useFormat,
  useScopedMutation,
  useScopedPages,
  useDebouncedValue,
  errorCode,
} from '@stuhelper/vue-core'
import { usePageFilters } from '../../shared/pageFilters'
import AppSelect from '../../shared/ui/AppSelect.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import FilterBar from '../../shared/ui/FilterBar.vue'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import type { Schema } from '../../shared/school'
import { packageTooLarge, useResourceOptions, download } from './api'

const { t } = useI18n()
const format = useFormat()
const keys = ['course_id', 'directory_id', 'category_id', 'q', 'field', 'value', 'sort'] as const
const {
  values: filters,
  replace,
  signature,
} = usePageFilters(keys, {
  defaults: { sort: 'recent' },
  aliases: { course_id: 'course_id' },
})
const { school, meta, courses, selected, search, label, directories, error, retry } =
  useResourceOptions(() => filters.value.course_id)
const chosen = ref<string[]>([])
const current = computed(() =>
  meta.value?.categories.find((c) => c.id === filters.value.category_id),
)
const fields = computed(() => current.value?.fields_schema?.filter((f) => f.filterable) ?? [])
const field = computed(() => fields.value.find((f) => f.key === filters.value.field))
const changeCourse = (course_id: string) => replace({ course_id, directory_id: '' })
const changeCategory = (category_id: string) => replace({ category_id, field: '', value: '' })
const active = computed(() => {
  const { course_id, directory_id, category_id, q, value } = filters.value
  const items = []
  if (course_id)
    items.push({
      key: 'course',
      label: selected.value?.name || course_id,
      clear: () => changeCourse(''),
    })
  if (directory_id)
    items.push({
      key: 'directory',
      label: directories.value.find((d) => d.id === directory_id)?.label || directory_id,
      clear: () => replace({ directory_id: '' }),
    })
  if (category_id)
    items.push({
      key: 'category',
      label: current.value ? label(current.value.names) : category_id,
      clear: () => changeCategory(''),
    })
  if (q) items.push({ key: 'q', label: q, clear: () => replace({ q: '' }) })
  if (field.value)
    items.push({
      key: 'field',
      label: [label(field.value.names), value].filter(Boolean).join(' · '),
      clear: () => replace({ field: '', value: '' }),
    })
  return items
})
watch([signature, school], () => {
  chosen.value = []
})
const filterScope = () => {
  const { course_id, directory_id, category_id, field, sort } = filters.value
  return [school.value, course_id, directory_id, category_id, field, sort]
}
const searchQuery = useDebouncedValue(() => filters.value.q, {
  resetOn: () => [...filterScope(), filters.value.value],
})
const attribute = useDebouncedValue(() => filters.value.value, { resetOn: filterScope })
const requestFilters = computed(() => ({
  ...filters.value,
  q: searchQuery.value,
  value: field.value?.type === 'choice' ? filters.value.value : attribute.value,
}))
const list = useScopedPages<Schema['ResourcesPage']>({
  name: 'resources',
  enabled: () => !!school.value,
  args: () => [school.value, requestFilters.value],
  load: async (api, cursor) => {
    const { course_id, directory_id, category_id, q, field, value, sort } = requestFilters.value
    const { data } = await api().GET('/api/v1/schools/{school}/resources', {
      params: {
        path: { school: school.value },
        query: {
          cursor,
          course_id: course_id || undefined,
          directory_id: directory_id || undefined,
          category_id: category_id || undefined,
          q: q || undefined,
          field: value ? field : undefined,
          value: value || undefined,
          sort: sort === 'title' ? 'title' : 'recent',
        },
      },
    })
    return data!
  },
})
const rows = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
const grouped = computed(() => {
  const key = current.value?.group_by_field
  const groups = new Map<string, Schema['Resource'][]>()
  for (const r of rows.value) {
    const name = key ? String(r.version.attributes?.[key] ?? t('common.notProvided')) : ''
    if (!groups.has(name)) groups.set(name, [])
    groups.get(name)!.push(r)
  }
  return groups
})
const overLimit = computed(() => {
  const ids = new Set(chosen.value)
  const files = rows.value.flatMap((item) => item.version.files.filter((file) => ids.has(file.id)))
  return files.length !== ids.size || packageTooLarge(files)
})
const zip = useScopedMutation<string[]>(async (http, file_ids, key) => {
  const signal = http.binarySignal
  const { data } = await http.api().POST('/api/v1/schools/{school}/resources/packages', {
    params: { path: { school: school.value }, header: { 'Idempotency-Key': key } },
    body: { file_ids },
  })
  signal.throwIfAborted()
  download(data!.download_path)
})
</script>
<template>
  <div class="resources appear">
    <PageHeader :title="t('resources.title')">
      <template #actions>
        <RouterLink class="btn" to="/me/resources">{{ t('resources.mine') }}</RouterLink>
        <RouterLink
          v-if="meta?.upload_enabled"
          class="btn btn-primary"
          :to="{
            path: '/resources/new',
            query: {
              school,
              course_id: filters.course_id || undefined,
              directory_id: filters.directory_id || undefined,
            },
          }"
          ><Plus />{{ t('resources.new') }}</RouterLink
        >
      </template>
    </PageHeader>
    <ChipScroller :label="t('resources.category')" :active="filters.category_id">
      <button class="d-chip" :aria-pressed="!filters.category_id" @click="changeCategory('')">
        {{ t('common.all') }}
      </button>
      <button
        v-for="c in meta?.categories"
        :key="c.id"
        class="d-chip"
        :aria-pressed="c.id === filters.category_id"
        @click="changeCategory(c.id!)"
      >
        {{ label(c.names) }}
      </button>
    </ChipScroller>
    <div class="columns">
      <aside class="card stack">
        <SearchField
          :model-value="filters.q"
          :placeholder="t('common.search')"
          :aria-label="t('common.search')"
          maxlength="150"
          @update:model-value="replace({ q: $event })"
        />
        <label class="field"
          >{{ t('academic.course') }}
          <AppSelect
            remote
            class="select"
            :model-value="filters.course_id"
            :selected-label="selected?.name"
            @search="search = $event"
            @update:model-value="changeCourse"
          >
            <option value="">{{ t('common.all') }}</option>
            <option v-for="c in courses" :key="c.id" :value="c.id">{{ c.name }}</option>
          </AppSelect>
        </label>
        <label v-if="filters.course_id" class="field"
          >{{ t('resources.directory') }}
          <AppSelect
            class="select"
            :model-value="filters.directory_id"
            @update:model-value="replace({ directory_id: $event })"
          >
            <option value="">{{ t('common.all') }}</option>
            <option v-for="d in directories" :key="d.id" :value="d.id">{{ d.label }}</option>
          </AppSelect>
        </label>
        <label class="field"
          >{{ t('browse.sort') }}
          <AppSelect
            class="select"
            :model-value="filters.sort"
            @update:model-value="replace({ sort: $event })"
          >
            <option value="recent">{{ t('resources.recent') }}</option>
            <option value="title">{{ t('resources.name') }}</option>
          </AppSelect>
        </label>
        <template v-if="fields.length">
          <label class="field"
            >{{ t('common.filters') }}
            <AppSelect
              class="select"
              :model-value="filters.field"
              @update:model-value="replace({ field: $event, value: '' })"
            >
              <option value="">{{ t('common.all') }}</option>
              <option v-for="f in fields" :key="f.key" :value="f.key">{{ label(f.names) }}</option>
            </AppSelect>
          </label>
          <AppSelect
            v-if="field?.type === 'choice' && field.choices?.length"
            class="select"
            :model-value="filters.value"
            :aria-label="label(field.names)"
            @update:model-value="replace({ value: $event })"
          >
            <option value="">{{ t('common.all') }}</option>
            <option v-for="v in field.choices" :key="v" :value="v">{{ v }}</option>
          </AppSelect>
          <input
            v-else-if="field"
            class="input"
            :value="filters.value"
            :aria-label="label(field.names)"
            @input="replace({ value: ($event.target as HTMLInputElement).value })"
          />
        </template>
        <ErrorNotice v-if="error" :code="errorCode(error)" @retry="retry" />
      </aside>
      <section class="stack">
        <FilterBar
          :items="active"
          @clear-all="
            replace({
              course_id: '',
              directory_id: '',
              category_id: '',
              q: '',
              field: '',
              value: '',
            })
          "
        />
        <button
          v-if="chosen.length"
          class="btn btn-primary"
          :disabled="zip.isPending.value || overLimit"
          @click="zip.mutate([...chosen])"
        >
          <Download />{{ t('resources.zip') }} ({{ chosen.length }}/50)
        </button>
        <p v-if="overLimit" class="notice notice-warning" role="alert">{{ t('resources.selectBatches') }}</p>
        <ErrorNotice v-if="zip.error.value" :code="errorCode(zip.error.value)" :retryable="false" />
        <PagedState
          :status="list.error.value ? 'error' : list.isPending.value ? 'loading' : 'ready'"
          :error="errorCode(list.error.value)"
          :count="rows.length"
          :filtered="!!active.length"
          :next="list.data.value?.pages.at(-1)?.next_cursor ?? ''"
          :appending="list.isFetchingNextPage.value"
          @more="list.fetchNextPage()"
          @retry="list.refetch()"
        >
          <template v-for="[group, items] in grouped" :key="group">
            <h2 v-if="group">{{ group }}</h2>
            <article v-for="r in items" :key="r.id" class="card stack">
              <div class="line split">
                <RouterLink class="card-title line" :to="'/resources/' + r.short_code">
                  <Files />{{ r.version.title }}
                </RouterLink>
                <FavoriteButton kind="resource" :id="r.id" />
              </div>
              <small class="muted"
                >{{ r.course_name }} · {{ r.uploader ?? t('common.unknown') }} ·
                {{ r.version.tags?.join(' · ') }}</small
              >
              <p v-if="r.version.description">{{ r.version.description.slice(0, 200) }}</p>
              <label v-for="f in r.version.files" :key="f.id" class="line file"
                ><input v-model="chosen" type="checkbox" :value="f.id" /><bdi>{{
                  f.display_name
                }}</bdi>
                · {{ format.bytes(f.size_bytes) }}</label
              >
            </article>
          </template>
        </PagedState>
      </section>
    </div>
  </div>
</template>
