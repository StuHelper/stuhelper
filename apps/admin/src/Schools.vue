<script setup lang="ts">
import { ref, watch } from 'vue'
import { Button, Card, Tabs, TabPane, Empty } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import {
  useAdminSchools,
  useCatalogAccess,
  useStructure,
  sections,
  type StructureKind,
  type StructureRow,
} from './catalog'
import CatalogAlert from './CatalogAlert.vue'
import CatalogTable from './CatalogTable.vue'
import StructureModal from './StructureModal.vue'

const { t } = useI18n()
const { school, allows, manages } = useCatalogAccess()
const schools = useAdminSchools()
const structure = useStructure()
const section = ref<keyof typeof sections>('campus')
const editing = ref<{ kind: StructureKind; row?: StructureRow }>()
watch(school, () => (editing.value = undefined))
async function reload() {
  const previous = editing.value
  const list = await schools.refetch()
  const result = await structure.refetch()
  if (!previous || previous !== editing.value || list.error || result.error) return
  const rows = previous.kind === 'school' ? list.data : result.data?.[sections[previous.kind]]
  const row = rows?.find((r) => r.id === previous.row?.id)
  editing.value = row ? { kind: previous.kind, row } : undefined
}
</script>
<template>
  <Card :title="t('catalog.list')">
    <template #extra>
      <Button
        v-if="allows('catalog.schools.manage')"
        type="primary"
        @click="editing = { kind: 'school' }"
        >{{ t('catalog.create', { kind: t('catalog.school') }) }}</Button
      >
    </template>
    <CatalogAlert :error="schools.error.value" read @reload="schools.refetch()" />
    <CatalogTable
      :fields="['slug', 'code', 'name']"
      :rows="schools.data.value ?? []"
      :busy="schools.isFetching.value"
    >
      <template #default="{ field, record }">
        <Button v-if="field === 'name'" type="link" @click="school = record.slug">{{
          record.name
        }}</Button>
        <template v-else-if="field === 'actions'">
          <Button
            v-if="allows('catalog.schools.manage')"
            type="link"
            size="small"
            @click="editing = { kind: 'school', row: record }"
            >{{ t('roles.edit') }}</Button
          >
        </template>
        <template v-else>{{ record.name }}</template>
      </template>
    </CatalogTable>
  </Card>
  <Card :title="[structure.data.value?.name, t('catalog.structure')].filter(Boolean).join(' · ')">
    <Empty v-if="!school" :description="t('catalog.chooseSchool')" />
    <CatalogAlert
      v-else-if="structure.error.value"
      :error="structure.error.value"
      read
      @reload="structure.refetch()"
    />
    <Tabs v-else v-model:active-key="section">
      <template #rightExtra>
        <Button v-if="manages()" type="primary" @click="editing = { kind: section }">{{
          t('catalog.create', { kind: t('catalog.' + section) })
        }}</Button>
      </template>
      <TabPane v-for="(collection, kind) in sections" :key="kind" :tab="t('catalog.' + kind)">
        <CatalogTable
          :fields="['name', kind === 'campus' ? 'slug' : kind === 'department' ? 'code' : 'order']"
          :rows="(structure.data.value?.[collection] ?? []) as StructureRow[]"
          :busy="structure.isFetching.value"
        >
          <template #default="{ field, record }">
            <template v-if="field === 'actions'">
              <Button
                v-if="manages()"
                type="link"
                size="small"
                @click="editing = { kind, row: record }"
                >{{ t('roles.edit') }}</Button
              >
            </template>
            <template v-else>{{ record.name }}</template>
          </template>
        </CatalogTable>
      </TabPane>
    </Tabs>
  </Card>
  <StructureModal
    v-if="editing"
    :key="editing.row?.revision"
    v-bind="editing"
    :school="school"
    @close="editing = undefined"
    @reload="reload"
  />
</template>
