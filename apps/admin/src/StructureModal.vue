<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { Alert, Button, Input, InputNumber, Modal, Select, Textarea } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import type { StructureKind, StructureRow } from './catalog'
import ReasonInput from './ReasonInput.vue'
import CatalogAlert from './CatalogAlert.vue'

const props = defineProps<{
  kind: StructureKind
  row?: StructureRow
  school: string
  formKey: number
  missing?: boolean
}>()
const emit = defineEmits<{ close: []; reload: [] }>()
const { t } = useI18n()
const { client } = useRuntime()
const form = reactive({
  name: '',
  slug: '',
  code: '',
  shortName: '',
  englishName: '',
  description: '',
  order: 0,
  status: 'active' as 'active' | 'inactive',
  reason: '',
})
function fill(row?: StructureRow) {
  form.name = row?.name ?? ''
  form.slug = row && 'slug' in row ? row.slug : ''
  form.code = row && 'code' in row ? row.code : ''
  form.shortName = row && 'short_name' in row ? row.short_name : ''
  form.englishName = row && 'english_name' in row ? row.english_name : ''
  form.description = row && 'description' in row ? row.description : ''
  form.order = row && 'sort_order' in row ? row.sort_order : 0
  form.status = row?.status === 'inactive' ? 'inactive' : 'active'
  form.reason = ''
}
fill(props.row)
watch(
  () => props.formKey,
  () => fill(props.row),
)
const draftKey = ref(crypto.randomUUID())
const { mutate, isPending, error } = useScopedMutation<void>(async (http) => {
  const { row, kind, school } = props
  const api = http.api()
  const header = { 'Idempotency-Key': draftKey.value }
  const params = { path: { school }, header }
  const common = {
    name: form.name.trim(),
    reason: form.reason.trim() || undefined,
    status: form.status,
  }
  const slug = form.slug.trim()
  if (kind === 'school') {
    const body = {
      ...common,
      code: form.code,
      short_name: form.shortName,
      english_name: form.englishName,
      description: form.description,
    }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}', {
        params: { path: { school: slug } },
        body: { ...body, revision: row.revision },
      })
    else await api.POST('/api/v1/admin/schools', { params: { header }, body: { ...body, slug } })
  } else if (kind === 'campus') {
    const body = { ...common, short_name: form.shortName }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/campuses/{campus}', {
        params: { path: { school, campus: slug } },
        body: { ...body, revision: row.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/campuses', { params, body: { ...body, slug } })
  } else if (kind === 'department') {
    const body = { ...common, code: form.code }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/departments/{id}', {
        params: { path: { school, id: row.id } },
        body: { ...body, revision: row.revision },
      })
    else await api.POST('/api/v1/admin/schools/{school}/departments', { params, body })
  } else {
    const body = { ...common, sort_order: form.order ?? 0 }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/taxonomies/{kind}/{id}', {
        params: { path: { school, kind, id: row.id } },
        body: { ...body, revision: row.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/taxonomies', {
        params,
        body: { ...body, kind },
      })
  }
  draftKey.value = crypto.randomUUID()
  await Promise.all(
    ['admin-schools', 'admin-structure'].map((name) =>
      client.invalidateQueries({ queryKey: [name] }),
    ),
  )
  emit('close')
})
function submit() {
  if (isPending.value || !form.name.trim()) return
  mutate()
}
</script>
<template>
  <Modal
    open
    :footer="null"
    :mask-closable="false"
    :closable="!isPending"
    :keyboard="!isPending"
    :title="t(row ? 'catalog.edit' : 'catalog.create', { kind: t('catalog.' + kind) })"
    @cancel="!isPending && emit('close')"
  >
    <form class="stack" @submit.prevent="submit">
      <Alert v-if="missing" type="warning" show-icon :message="t('catalog.entryGone')" />
      <label v-if="kind === 'school' || kind === 'campus'"
        >{{ t('catalog.slug') }}
        <Input
          v-model:value="form.slug"
          name="slug"
          required
          :disabled="!!row"
          :minlength="kind === 'school' ? 2 : 1"
          :maxlength="48"
          pattern="[a-z0-9][a-z0-9\-]*"
        />
      </label>
      <label
        >{{ t('catalog.name')
        }}<Input v-model:value="form.name" name="name" required :maxlength="200"
      /></label>
      <label v-if="kind === 'school' || kind === 'campus'"
        >{{ t('catalog.shortName')
        }}<Input v-model:value="form.shortName" name="short_name" :maxlength="100"
      /></label>
      <label v-if="kind === 'school' || kind === 'department'"
        >{{ t('catalog.code') }}<Input v-model:value="form.code" name="code" :maxlength="64"
      /></label>
      <template v-if="kind === 'school'">
        <label
          >{{ t('catalog.englishName')
          }}<Input v-model:value="form.englishName" name="english_name" :maxlength="300"
        /></label>
        <label
          >{{ t('catalog.description')
          }}<Textarea
            v-model:value="form.description"
            name="description"
            :rows="3"
            :maxlength="10000"
        /></label>
      </template>
      <label v-if="kind === 'category' || kind === 'nature'"
        >{{ t('catalog.order')
        }}<InputNumber v-model:value="form.order" name="sort_order" :precision="0"
      /></label>
      <label
        >{{ t('catalog.status')
        }}<Select
          v-model:value="form.status"
          :options="
            ['active', 'inactive'].map((value) => ({ value, label: t('catalog.' + value) }))
          "
      /></label>
      <ReasonInput v-model="form.reason" />
      <CatalogAlert :error="error" :can-reload="!!row" @reload="emit('reload')" />
      <div class="row">
        <Button
          type="primary"
          html-type="submit"
          :loading="isPending"
          :disabled="!form.name.trim()"
          >{{ t('policies.save') }}</Button
        >
        <Button :disabled="isPending" @click="emit('close')">{{ t('common.cancel') }}</Button>
      </div>
    </form>
  </Modal>
</template>
