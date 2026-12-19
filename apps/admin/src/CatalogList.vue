<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Input, RadioGroup, Select } from 'ant-design-vue'
import { useRuntime } from '@stuhelper/vue-core'
import {
  useCatalogAccess,
  useCatalogPages,
  type Entry,
  type Kind,
  type Schema,
  type Status,
} from './catalog'
import CatalogTable from './CatalogTable.vue'
import CatalogAlert from './CatalogAlert.vue'
import CatalogDrawer from './CatalogDrawer.vue'

const props = defineProps<{ structure: Schema['Structure'] }>()
const { t } = useI18n()
const { client } = useRuntime()
const { allows, manages } = useCatalogAccess()
const kind = ref<Kind>('course')
const status = ref<Status>('all')
const text = ref('')
const keyword = ref('')
const campus = ref(allows('catalog.read') ? '' : (props.structure.campuses[0]?.slug ?? ''))
const campuses = computed(() => [
  ...(allows('catalog.read') ? [{ label: t('catalog.allCampuses'), value: '' }] : []),
  ...props.structure.campuses.map((c) => ({ label: c.name, value: c.slug })),
])
const fields = computed(() => [
  'name',
  'shortCode',
  ...(kind.value === 'course' ? ['courseCode', 'credits'] : ['teacherTitle']),
  'department',
  'campus',
])
const { pages, rows } = useCatalogPages({
  kind: () => kind.value,
  query: () => ({
    q: keyword.value || undefined,
    status: status.value,
    campus: campus.value || undefined,
  }),
})
const editing = ref<{ entry?: Entry; formKey: number; missing?: boolean }>()
const findCampus = (id: string | null) => props.structure.campuses.find((c) => c.id === id)
const writable = computed(() => props.structure.campuses.filter((c) => manages(c.slug)))
function search() {
  if (keyword.value === text.value.trim()) {
    if (allows('catalog.read', campus.value || '*')) void pages.refetch()
  } else keyword.value = text.value.trim()
}
async function reload() {
  const previous = editing.value
  if (!previous) return
  await client.invalidateQueries({ queryKey: ['admin-catalog'] })
  const result = await pages.refetch()
  if (result.error || previous !== editing.value) return
  const entry = rows.value.find((r) => r.id === previous.entry?.id)
  if (entry && entry.status !== 'merged') {
    editing.value = { entry, formKey: previous.formKey + 1 }
  } else {
    editing.value = { ...previous, missing: true }
  }
}
</script>
<template>
  <Card>
    <form class="row filters catalog-filters" @submit.prevent="search">
      <RadioGroup
        v-model:value="kind"
        option-type="button"
        button-style="solid"
        :aria-label="t('catalog.kind')"
        :options="['course', 'teacher'].map((value) => ({ value, label: t('catalog.' + value) }))"
      />
      <label
        >{{ t('catalog.keyword')
        }}<Input v-model:value="text" name="keyword" :maxlength="128" allow-clear
      /></label>
      <label
        >{{ t('scope.campus')
        }}<Select v-model:value="campus" :options="campuses" data-testid="catalog-campus"
      /></label>
      <label
        >{{ t('catalog.status')
        }}<Select
          v-model:value="status"
          :options="
            ['all', 'active', 'inactive', 'merged'].map((value) => ({
              value,
              label: t('catalog.' + value),
            }))
          "
          data-testid="catalog-status"
      /></label>
      <Button type="primary" html-type="submit">{{ t('catalog.search') }}</Button>
      <Button v-if="manages() || writable.length" @click="editing = { formKey: 0 }">{{
        t('catalog.create', { kind: t('catalog.' + kind) })
      }}</Button>
    </form>
  </Card>
  <Card :title="structure.name">
    <CatalogAlert
      :error="pages.error.value"
      read
      @reload="pages.isFetchNextPageError.value ? pages.fetchNextPage() : pages.refetch()"
    />
    <CatalogTable :fields="fields" :rows="rows" :busy="pages.isLoading.value">
      <template #campus="{ record }">{{ findCampus(record.campus_id)?.name || '—' }}</template>
      <template #department="{ record }">{{
        structure.departments.find((d) => d.id === record.department_id)?.name || '—'
      }}</template>
      <template #actions="{ record }">
        <Button
          v-if="record.status !== 'merged' && manages(findCampus(record.campus_id)?.slug)"
          type="link"
          size="small"
          @click="editing = { entry: record, formKey: 0 }"
          >{{ t('roles.edit') }}</Button
        >
      </template>
    </CatalogTable>
    <Button
      v-if="pages.hasNextPage.value"
      class="load-more"
      :loading="pages.isFetching.value"
      @click="pages.fetchNextPage()"
      >{{ t('catalog.more') }}</Button
    >
  </Card>
  <CatalogDrawer
    v-if="editing"
    :entry="editing.entry"
    :form-key="editing.formKey"
    :missing="editing.missing"
    :structure="structure"
    :campuses="writable"
    :campus="campus"
    :kind="kind"
    @reload="reload"
    @close="editing = undefined"
  />
</template>
