<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  useScopedQuery,
  useScopedMutation,
  useSchoolScope,
  useRuntime,
  errorCode,
  useErrorText,
} from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import {
  Card,
  Popconfirm,
  Button,
  Tag,
  Alert,
  Input,
  Space,
  Checkbox,
  Select,
  InputNumber,
  Switch,
} from 'ant-design-vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import LocalizedNames from './LocalizedNames.vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import type { Schema } from '../moderation/api'
type Item = Schema['TaxWriteBody']
const { t, locale } = useI18n(),
  route = useRoute(),
  school = useSchoolScope()
const directory = computed(() => route.path.endsWith('directories'))
const categories = '/api/v1/admin/schools/{school}/resource-categories'
const directories = '/api/v1/admin/schools/{school}/resource-directories'
const { principal } = useRuntime()
const course = ref(String(route.query.course_id ?? ''))
const keyword = ref(''),
  search = ref('')
watch(keyword, (value, _, cleanup) => {
  const timer = setTimeout(() => {
    search.value = value.trim()
  }, 250)
  cleanup(() => clearTimeout(timer))
})
const { data, error, refetch } = useScopedQuery(
  'resource-taxonomy',
  async (api) => {
    if (!school.value || (directory.value && !course.value)) return []
    const path = { school: school.value }
    return (
      (directory.value
        ? (await api().GET(directories, { params: { path, query: { course_id: course.value } } }))
            .data
        : (await api().GET(categories, { params: { path } })).data) ?? []
    )
  },
  () => [school.value, directory.value, course.value],
)
function courseOptions(id: boolean) {
  return useScopedQuery(
    'resource-admin-courses',
    async (api) => {
      if (!directory.value || !school.value || (id && !course.value)) return []
      const query = id ? { id: course.value } : { q: search.value, limit: 30 }
      const { data } = await api().GET('/api/v1/admin/schools/{school}/resource-courses', {
        params: { path: { school: school.value }, query },
      })
      return data ?? []
    },
    () => [school.value, directory.value, id, id ? course.value : search.value],
  )
}
const courses = courseOptions(false)
const selected = courseOptions(true)
function retryCourses() {
  if (courses.error.value) void courses.refetch()
  if (selected.error.value) void selected.refetch()
}
const choices = computed(() => {
  const rows = new Map(
    [...(selected.data.value ?? []), ...(courses.data.value ?? [])].map((c) => [c.id, c]),
  )
  return Array.from(rows.values(), (c) => ({ value: c.id, label: c.name }))
})
const blank = (): Item => ({
  names: {},
  status: 'active',
  fields_schema: [],
  course_id: directory.value ? course.value : undefined,
})
const form = ref<Item>(blank())
const disabled = computed(
  () =>
    mutation.isPending.value || (!principal.value?.is_super_admin && !form.value.reason?.trim()),
)
const label = (v: Item) => v.names[locale.value] || v.names['zh-CN']
const tree = computed(() => {
  const children = new Map<string, Item[]>()
  for (const row of data.value ?? []) {
    const parent = row.parent_id ?? ''
    if (!children.has(parent)) children.set(parent, [])
    children.get(parent)!.push(row)
  }
  const result: { row: Item; depth: number }[] = []
  function visit(parent: string, depth: number) {
    for (const row of children.get(parent) ?? []) {
      result.push({ row, depth })
      visit(row.id!, depth + 1)
    }
  }
  visit('', 0)
  return result
})
function select(item: Item) {
  form.value = JSON.parse(JSON.stringify(item))
  form.value.fields_schema ??= []
}
watch([school, directory], () => {
  course.value = ''
  search.value = ''
  keyword.value = ''
  select(blank())
})
watch(course, () => {
  search.value = ''
  keyword.value = ''
  select(blank())
})
watch(
  () => route.query.course_id,
  (id) => {
    course.value = String(id ?? '')
  },
)
const mutation = useScopedMutation<{ item: Item; remove: boolean }>(
  async (http, { item, remove }, key) => {
    const api = http.api(),
      header = { 'Idempotency-Key': key },
      path = { school: school.value, id: item.id! }
    const params = { path, header }
    if (remove)
      await api.DELETE('/api/v1/admin/schools/{school}/resource-directories/{id}', {
        params,
        body: { expected_revision: item.revision!, reason: item.reason },
      })
    else if (item.id)
      await api.PUT(
        directory.value
          ? '/api/v1/admin/schools/{school}/resource-directories/{id}'
          : '/api/v1/admin/schools/{school}/resource-categories/{id}',
        { params, body: item },
      )
    else
      await api.POST(directory.value ? directories : categories, {
        params: { path: { school: school.value }, header },
        body: item,
      })
    select(blank())
    await refetch()
  },
)
function save(remove = false) {
  if (disabled.value) return
  const item = JSON.parse(JSON.stringify(form.value)) as Item
  if (!item.parent_id) delete item.parent_id
  mutation.mutate({ item, remove })
}
const errorText = useErrorText()
</script>
<template>
  <AdminPage :title="t(directory ? 'resources.directories' : 'resources.categories')">
    <Alert v-if="!school" type="info" :message="t('catalog.chooseSchool')" />
    <div v-else class="grid gap-4 lg:grid-cols-2">
      <Card>
        <template v-if="directory">
          <label
            >{{ t('resources.course') }}
            <Select
              v-model:value="course"
              class="mb-3 w-full"
              show-search
              :filter-option="false"
              :options="choices"
              :loading="courses.isFetching.value"
              @search="keyword = $event"
            />
          </label>
          <LoadState
            v-if="courses.error.value || selected.error.value"
            status="error"
            :error="errorCode(courses.error.value || selected.error.value)"
            @retry="retryCourses"
          />
        </template>
        <template v-if="!directory || course">
          <Button class="mb-3" @click="select(blank())">{{ t('resources.new') }}</Button>
          <LoadState
            :status="error ? 'error' : data ? 'ready' : 'loading'"
            :empty="!tree.length"
            :error="errorCode(error)"
            @retry="refetch()"
          >
            <div
              v-for="{ row, depth } in tree"
              :key="row.id"
              :style="{ paddingInlineStart: depth + 'rem' }"
              class="flex items-center gap-2"
            >
              <Button type="link" @click="select(row)">{{ label(row) }}</Button>
              <Tag v-if="row.slug">{{ row.slug }}</Tag>
            </div>
          </LoadState>
        </template>
      </Card>
      <Card v-if="!directory || course" :title="form.id ? t('resources.edit') : t('resources.new')">
        <form class="grid gap-3" @submit.prevent="save()">
          <label v-if="!directory"
            >{{ t('resources.slug') }}<Input v-model:value="form.slug" name="slug" required
          /></label>
          <label v-else
            >{{ t('resources.parent') }}
            <Select
              v-model:value="form.parent_id"
              allow-clear
              class="w-full"
              :options="
                tree
                  .filter((x) => x.row.id !== form.id)
                  .map((x) => ({ value: x.row.id, label: label(x.row) }))
              "
            />
          </label>
          <LocalizedNames v-model="form.names" />
          <Space
            ><InputNumber
              v-model:value="form.sort_order"
              :placeholder="t('resources.order')"
            /><Switch
              v-model:checked="form.status"
              checked-value="active"
              un-checked-value="inactive"
            />{{ t('resources.active') }}</Space
          >
          <template v-if="!directory">
            <Card v-for="(f, i) in form.fields_schema" :key="i" size="small">
              <div class="grid gap-2">
                <Input v-model:value="f.key" required :placeholder="t('resources.slug')" />
                <LocalizedNames v-model="f.names" />
                <Select
                  v-model:value="f.type"
                  :options="
                    ['text', 'integer', 'choice'].map((value) => ({
                      value,
                      label: t('resources.' + value),
                    }))
                  "
                />
                <Select
                  v-if="f.type === 'choice'"
                  v-model:value="f.choices"
                  mode="tags"
                  :placeholder="t('resources.choices')"
                />
                <Checkbox v-model:checked="f.filterable">{{
                  t('resources.filter')
                }}</Checkbox><Checkbox v-model:checked="f.groupable">{{
                  t('resources.group')
                }}</Checkbox>
                <Button danger @click="form.fields_schema?.splice(i, 1)">{{
                  t('resources.delete')
                }}</Button>
              </div></Card
            >
            <Button @click="form.fields_schema?.push({ key: '', type: 'text', names: {} })">{{
              t('resources.field')
            }}</Button>
            <Select
              v-model:value="form.group_by_field"
              allow-clear
              :placeholder="t('resources.group')"
              :options="
                form.fields_schema
                  ?.filter((f) => f.groupable)
                  .map((f) => ({ value: f.key, label: f.names['zh-CN'] }))
              "
            />
          </template>
          <ReasonInput v-model="form.reason" />
          <Alert
            v-if="mutation.error.value"
            type="error"
            :message="errorText(mutation.error.value)"
          />
          <Button
            type="primary"
            html-type="submit"
            :disabled="disabled"
            :loading="mutation.isPending.value"
            >{{ t('policies.save') }}</Button
          >
          <Popconfirm
            v-if="directory && form.id"
            :disabled="disabled"
            :title="t('resources.confirmDelete')"
            @confirm="save(true)"
          >
            <Button danger :disabled="disabled">{{ t('resources.delete') }}</Button>
          </Popconfirm>
        </form>
      </Card>
    </div>
  </AdminPage>
</template>
