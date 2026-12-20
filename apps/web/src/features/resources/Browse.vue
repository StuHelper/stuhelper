<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Files, Download, Plus } from 'lucide-vue-next'
import { useScopedMutation, useScopedQuery, errorKey } from '@stuhelper/vue-core'
import { useResourceOptions, download } from './api'
const { t } = useI18n()
const route = useRoute()
const { school, meta, courses, label, directories, error } = useResourceOptions()
const course = ref(String(route.query.course_id ?? ''))
const directory = ref('')
const category = ref('')
const field = ref('')
const value = ref('')
const sort = ref<'recent' | 'title'>('recent')
const q = ref('')
const offset = ref(0)
const chosen = ref<string[]>([])
const current = computed(() => meta.value?.categories.find((c) => c.id === category.value))
const fields = computed(() => current.value?.fields_schema?.filter((f) => f.filterable) ?? [])
const choices = computed(() => fields.value.find((f) => f.key === field.value)?.choices)
watch(course, () => (directory.value = ''))
watch(category, () => (field.value = ''))
watch(field, () => (value.value = ''))
const filters = computed(() => ({
  course_id: course.value || undefined,
  directory_id: directory.value || undefined,
  category_id: category.value || undefined,
  q: q.value || undefined,
  field: value.value ? field.value : undefined,
  value: value.value || undefined,
  sort: sort.value,
}))
watch([filters, school], () => {
  offset.value = 0
  chosen.value = []
})
const list = useScopedQuery(
  'resources',
  async (api) =>
    school.value
      ? ((
          await api().GET('/api/v1/schools/{school}/resources', {
            params: {
              path: { school: school.value },
              query: { ...filters.value, offset: offset.value },
            },
          })
        ).data ?? [])
      : [],
  () => [school.value, filters.value, offset.value],
)
const grouped = computed(() => {
  const key = current.value?.group_by_field
  const rows = new Map<string, NonNullable<typeof list.data.value>>()
  for (const r of list.data.value ?? []) {
    const name = key ? String(r.version.attributes?.[key] ?? t('common.notProvided')) : ''
    rows.set(name, [...(rows.get(name) ?? []), r])
  }
  return rows
})
const zip = useScopedMutation<string[]>(async (http, file_ids) => {
  const { data } = await http
    .api()
    .POST('/api/v1/schools/{school}/resources/packages', {
      params: { path: { school: school.value } },
      body: { file_ids },
    })
  download(data!.download_path)
})
</script>
<template>
  <div class="resources appear">
    <header class="line split">
      <h1>{{ t('resources.title') }}</h1>
      <div class="line">
        <RouterLink class="btn" to="/me/resources">{{ t('resources.mine') }}</RouterLink>
        <RouterLink
          v-if="meta?.upload_enabled"
          class="btn btn-primary"
          :to="{
            path: '/resources/new',
            query: { school, course_id: course, directory_id: directory },
          }"
          ><Plus />{{ t('resources.new') }}</RouterLink
        >
      </div>
    </header>
    <div class="columns">
      <aside class="card stack">
        <label class="field"
          >{{ t('common.search') }}<input v-model="q" type="search" maxlength="150"
        /></label>
        <label class="field"
          >{{ t('academic.course')
          }}<select v-model="course">
            <option value="">{{ t('common.all') }}</option>
            <option v-for="c in courses" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select></label
        >
        <label v-if="course" class="field"
          >{{ t('resources.directory')
          }}<select v-model="directory">
            <option value="">{{ t('common.all') }}</option>
            <option v-for="d in directories(course)" :key="d.id" :value="d.id">
              {{ d.label }}
            </option>
          </select></label
        >
        <label class="field"
          >{{ t('browse.sort')
          }}<select v-model="sort">
            <option value="recent">{{ t('resources.recent') }}</option>
            <option value="title">{{ t('resources.name') }}</option>
          </select></label
        >
        <template v-if="fields.length">
          <label class="field"
            >{{ t('common.filters')
            }}<select v-model="field">
              <option value="">{{ t('common.all') }}</option>
              <option v-for="f in fields" :key="f.key" :value="f.key">{{ label(f.names) }}</option>
            </select></label
          >
          <select v-if="field && choices" v-model="value" :aria-label="field">
            <option value="">{{ t('common.all') }}</option>
            <option v-for="v in choices" :key="v">{{ v }}</option>
          </select>
          <input v-else-if="field" v-model="value" :aria-label="field" />
        </template>
      </aside>
      <section class="stack">
        <div class="line">
          <button class="btn btn-sm" :class="{ chosen: !category }" @click="category = ''">
            {{ t('common.all') }}
          </button>
          <button
            v-for="c in meta?.categories"
            :key="c.id"
            class="btn btn-sm"
            :class="{ chosen: c.id === category }"
            @click="category = c.id!"
          >
            {{ label(c.names) }}
          </button>
        </div>
        <button
          v-if="chosen.length"
          class="btn btn-primary"
          :disabled="zip.isPending.value || chosen.length > 50"
          @click="zip.mutate([...chosen])"
        >
          <Download />{{ t('resources.zip') }} ({{ chosen.length }}/50)
        </button>
        <p v-if="error || list.error.value || zip.error.value" role="alert">
          {{ t(errorKey(error || list.error.value || zip.error.value)) }}
        </p>
        <p v-else-if="list.isPending.value">{{ t('common.loading') }}</p>
        <p v-else-if="!grouped.size">{{ t('common.empty') }}</p>
        <template v-for="[group, items] in grouped" :key="group"
          ><h2 v-if="group">{{ group }}</h2>
          <article v-for="r in items" :key="r.id" class="card stack">
            <RouterLink class="card-title line" :to="'/resources/' + r.short_code"
              ><Files />{{ r.version.title }}</RouterLink
            >
            <small class="muted"
              >{{ r.course_name }} · {{ r.uploader ?? t('common.unknown') }} ·
              {{ r.version.tags?.join(' · ') }}</small
            >
            <p v-if="r.version.description">{{ r.version.description.slice(0, 200) }}</p>
            <label v-for="f in r.version.files" :key="f.id" class="line file"
              ><input v-model="chosen" type="checkbox" :value="f.id" /><bdi>{{
                f.display_name
              }}</bdi>
              · {{ f.size_bytes }} B</label
            >
          </article></template
        >
        <div class="line">
          <button v-if="offset" class="btn" @click="offset -= 50">{{ t('common.back') }}</button
          ><button v-if="list.data.value?.length === 50" class="btn" @click="offset += 50">
            {{ t('common.next') }}
          </button>
        </div>
      </section>
    </div>
  </div>
</template>
