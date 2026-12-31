<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Button, Card, Tabs, TabPane, Empty } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import {
  useAdminSchools,
  useAdminTerms,
  useCatalogAccess,
  useStructure,
  sections,
  type StructureKind,
  type StructureRow,
} from './api'
import AdminPage from '../../shared/ui/AdminPage.vue'
import CatalogAlert from './CatalogAlert.vue'
import CatalogTable from './CatalogTable.vue'
import StructureModal from './StructureModal.vue'

const { t } = useI18n()
const route = useRoute()
const { school, allows, manages } = useCatalogAccess()
const schools = useAdminSchools()
const terms = useAdminTerms()
const structure = useStructure()
const section = ref<keyof typeof sections>('campus')
watch(
  () => route.query.tab,
  (raw) => {
    const key = raw === 'terms' ? 'term' : typeof raw === 'string' ? raw : ''
    if (key in sections && (key !== 'term' || allows('catalog.read'))) {
      section.value = key as keyof typeof sections
    }
  },
  { immediate: true },
)
const editing = ref<{
  kind: StructureKind
  row?: StructureRow
  formKey: number
  missing?: boolean
}>()
watch(school, () => (editing.value = undefined))
async function reload() {
  const previous = editing.value
  if (!previous) return
  const kind = previous.kind
  const result =
    kind === 'school'
      ? await schools.refetch()
      : kind === 'term'
        ? await terms.refetch()
        : await structure.refetch()
  if (previous !== editing.value || result.error) return
  const rows =
    kind === 'school'
      ? schools.data.value
      : kind === 'term'
        ? terms.data.value
        : structure.data.value?.[sections[kind]]
  const row = rows?.find((r) => r.id === previous.row?.id)
  if (row) editing.value = { kind: previous.kind, row, formKey: previous.formKey + 1 }
  else editing.value = { ...previous, missing: true }
}
</script>
<template>
  <AdminPage :title="t('catalog.schools')">
    <div class="flex flex-col gap-4">
      <Card :bordered="false" :title="t('catalog.list')">
        <template #extra>
          <Button
            v-if="allows('catalog.schools.manage')"
            type="primary"
            @click="editing = { kind: 'school', formKey: 0 }"
            >{{ t('catalog.create', { kind: t('catalog.school') }) }}</Button
          >
        </template>
        <CatalogAlert :error="schools.error.value" read @reload="schools.refetch()" />
        <CatalogTable
          :fields="['slug', 'code', 'name']"
          :rows="schools.data.value ?? []"
          :busy="schools.isFetching.value"
        >
          <template #name="{ record }">
            <Button type="link" @click="school = record.slug">{{ record.name }}</Button>
          </template>
          <template #actions="{ record }">
            <Button
              v-if="allows('catalog.schools.manage')"
              type="link"
              size="small"
              @click="editing = { kind: 'school', row: record, formKey: 0 }"
              >{{ t('roles.edit') }}</Button
            >
          </template>
        </CatalogTable>
      </Card>
      <Card
        :bordered="false"
        :title="[structure.data.value?.name, t('catalog.structure')].filter(Boolean).join(' · ')"
      >
        <Empty v-if="!school" :description="t('catalog.chooseSchool')" />
        <CatalogAlert
          v-else-if="structure.error.value"
          :error="structure.error.value"
          read
          @reload="structure.refetch()"
        />
        <Tabs v-else v-model:active-key="section">
          <template #rightExtra>
            <Button
              v-if="manages()"
              type="primary"
              @click="editing = { kind: section, formKey: 0 }"
              >{{ t('catalog.create', { kind: t('catalog.' + section) }) }}</Button
            >
          </template>
          <TabPane
            v-for="(collection, kind) in sections"
            :key="kind"
            :tab="t('catalog.' + kind)"
            :disabled="kind === 'term' && !allows('catalog.read')"
          >
            <CatalogAlert
              v-if="kind === 'term'"
              :error="terms.error.value"
              read
              @reload="terms.refetch()"
            />
            <CatalogTable
              :fields="
                kind === 'term'
                  ? ['name', 'code', 'starts_on', 'ends_on']
                  : ['name', kind === 'campus' ? 'slug' : kind === 'department' ? 'code' : 'order']
              "
              :rows="
                (collection === 'terms'
                  ? (terms.data.value ?? [])
                  : (structure.data.value?.[collection] ?? [])) as StructureRow[]
              "
              :busy="kind === 'term' ? terms.isFetching.value : structure.isFetching.value"
            >
              <template #actions="{ record }">
                <Button
                  v-if="manages()"
                  type="link"
                  size="small"
                  @click="editing = { kind, row: record, formKey: 0 }"
                  >{{ t('roles.edit') }}</Button
                >
              </template>
            </CatalogTable>
          </TabPane>
        </Tabs>
      </Card>
      <StructureModal
        v-if="editing"
        v-bind="editing"
        :school="school"
        @close="editing = undefined"
        @reload="reload"
      />
    </div>
  </AdminPage>
</template>
