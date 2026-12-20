<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useScopedQuery, useScopedMutation, useSchoolScope, errorKey } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import {
  Card,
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
import AdminPage from '../../shared/ui/AdminPage.vue'
import type { Schema } from '../moderation/api'
type Item = Schema['TaxWriteBody']
const { t, locale } = useI18n(),
  route = useRoute(),
  school = useSchoolScope()
const directory = computed(() => route.path.endsWith('directories'))
const categories = '/api/v1/admin/schools/{school}/resource-categories'
const directories = '/api/v1/admin/schools/{school}/resource-directories'
const { data, error, refetch } = useScopedQuery(
  'resource-taxonomy',
  async (api) => {
    if (!school.value) return []
    const params = { path: { school: school.value } }
    return (await api().GET(directory.value ? directories : categories, { params })).data ?? []
  },
  () => [school.value, directory.value],
)
const courses = useScopedQuery(
  'resource-admin-courses',
  async (api) => {
    if (!directory.value || !school.value) return []
    const rows: Schema['CourseItem'][] = []
    let cursor: string | undefined
    do {
      const { data } = await api().GET('/api/v1/admin/schools/{school}/courses', {
        params: { path: { school: school.value }, query: { cursor, status: 'active', limit: 50 } },
      })
      rows.push(...data!.items)
      cursor = data!.next_cursor
    } while (cursor)
    return rows
  },
  () => [school.value, directory.value],
)
const blank = (): Item => ({ names: {}, status: 'active', fields_schema: [] })
const form = ref<Item>(blank())
const label = (v: Item) => v.names[locale.value] || v.names['zh-CN']
const tree = computed(() => {
  const rows = data.value ?? []
  function visit(parent: string | undefined, depth: number): { row: Item; depth: number }[] {
    return rows
      .filter((r) => r.parent_id === parent)
      .flatMap((row) => [{ row, depth }, ...visit(row.id, depth + 1)])
  }
  return visit(undefined, 0)
})
function select(item: Item) {
  form.value = JSON.parse(JSON.stringify(item))
  form.value.fields_schema ??= []
}
watch([school, directory], () => select(blank()))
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
  const item = JSON.parse(JSON.stringify(form.value)) as Item
  if (!item.parent_id) delete item.parent_id
  mutation.mutate({ item, remove })
}
</script>
<template>
  <AdminPage :title="t(directory ? 'resources.directories' : 'resources.categories')">
    <Alert v-if="!school" type="info" :message="t('catalog.chooseSchool')" />
    <div v-else class="grid gap-4 lg:grid-cols-2">
      <Card>
        <Alert
          v-if="error || courses.error.value"
          type="error"
          :message="t(errorKey(error || courses.error.value))"
        />
        <Button class="mb-3" @click="select(blank())">{{ t('resources.new') }}</Button>
        <div
          v-for="{ row, depth } in tree"
          :key="row.id"
          :style="{ paddingInlineStart: depth + 'rem' }"
          class="flex items-center gap-2"
        >
          <Button type="link" @click="select(row)">{{ label(row) }}</Button>
          <Tag>{{ row.slug || courses.data.value?.find((c) => c.id === row.course_id)?.name }}</Tag>
        </div>
      </Card>
      <Card :title="form.id ? t('resources.edit') : t('resources.new')">
        <form class="grid gap-3" @submit.prevent="save()">
          <label v-if="!directory"
            >{{ t('resources.slug') }}<Input v-model:value="form.slug" name="slug" required
          /></label>
          <template v-else>
            <label
              >{{ t('resources.course')
              }}<Select
                v-model:value="form.course_id"
                class="w-full"
                :disabled="!!form.id"
                show-search
                option-filter-prop="label"
                :options="courses.data.value?.map((c) => ({ value: c.id, label: c.name }))"
                @change="form.parent_id = undefined"
            /></label>
            <label
              >{{ t('resources.parent')
              }}<Select
                v-model:value="form.parent_id"
                allow-clear
                class="w-full"
                :options="
                  tree
                    .filter((x) => x.row.course_id === form.course_id && x.row.id !== form.id)
                    .map((x) => ({ value: x.row.id, label: label(x.row) }))
                "
            /></label>
          </template>
          <label v-for="lang in ['zh-CN', 'en-US']" :key="lang"
            >{{ lang
            }}<Input v-model:value="form.names[lang]" :name="lang" :required="lang === 'zh-CN'"
          /></label>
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
                <Input
                  v-for="lang in ['zh-CN', 'en-US']"
                  :key="lang"
                  v-model:value="f.names[lang]"
                  :placeholder="lang"
                  :required="lang === 'zh-CN'"
                />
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
          <Input v-model:value="form.reason" :placeholder="t('resources.reason')" />
          <Alert
            v-if="mutation.error.value"
            type="error"
            :message="t(errorKey(mutation.error.value))"
          />
          <Button type="primary" html-type="submit" :loading="mutation.isPending.value">{{
            t('policies.save')
          }}</Button>
          <Button v-if="directory && form.id" danger @click="save(true)">{{
            t('resources.delete')
          }}</Button>
        </form>
      </Card>
    </div>
  </AdminPage>
</template>
