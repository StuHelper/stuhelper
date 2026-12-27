<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, InputNumber, Modal, Space, Tag } from 'ant-design-vue'
import { HttpError, type components } from '@stuhelper/client-core'
import { useErrorText, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import WikiPlacement from './WikiPlacement.vue'
type Schema = components['schemas']
type Section = Schema['WikiSectionInfo']
type Write =
  | { create: Schema['CreateSectionInputBody'] }
  | { id: string; update: Schema['UpdateSectionInputBody'] }
const props = defineProps<{ school: string; routeCode?: string }>()
const { t, locale } = useI18n()
const { principal } = useRuntime()
const errorText = useErrorText()
const path = { school: props.school }
const sections = useScopedQuery(
  'admin-wiki-sections',
  async (api) =>
    (await api().GET('/api/v1/admin/schools/{school}/wiki/sections', { params: { path } })).data!.items,
  () => path,
  { recoverAfterDenial: () => false },
)
const write = useScopedMutation<Write>(async (http, input, key) => {
  const header = { 'Idempotency-Key': key }
  if ('create' in input)
    await http.api().POST('/api/v1/admin/schools/{school}/wiki/sections', {
      params: { path, header },
      body: input.create,
    })
  else
    await http.api().PATCH('/api/v1/admin/schools/{school}/wiki/sections/{id}', {
      params: { path: { ...path, id: input.id }, header },
      body: input.update,
    })
})
const dialog = ref(false)
const section = shallowRef<Section>()
const slug = ref('')
const names = ref<Record<string, string>>({})
const nav = ref('')
const sort = ref(0)
const reason = ref('')
const archive = ref(false)
const conflict = computed(() => write.error.value instanceof HttpError && write.error.value.status === 409)
function edit(item?: Section, toggle = false) {
  write.reset()
  section.value = item
  slug.value = item?.slug || ''
  names.value = { 'zh-CN': '', 'en-US': '', ...item?.names }
  nav.value = item?.nav_group ?? ''
  sort.value = item?.sort_order ?? 0
  reason.value = ''
  archive.value = toggle
  dialog.value = true
}
const title = computed(() =>
  !section.value
    ? t('catalog.create', { kind: t('wiki.section') })
    : !archive.value
      ? t('page.common.edit')
      : t(section.value.status === 'active' ? 'wiki.archive' : 'wiki.enable'),
)
function save() {
  if (write.isPending.value || (!principal.value?.is_super_admin && !reason.value.trim())) return
  const item = section.value
  const fields = {
    names: names.value,
    nav_group: nav.value,
    sort_order: sort.value ?? 0,
    reason: reason.value.trim(),
  }
  const input: Write = item
    ? {
        id: item.id,
        update: {
          expected_section_revision: item.revision,
          ...(archive.value
            ? { status: item.status === 'active' ? 'archived' : 'active', reason: fields.reason }
            : fields),
        },
      }
    : { create: { ...fields, slug: slug.value } }
  write.mutate(input, {
    onSuccess: () => {
      dialog.value = false
      void sections.refetch()
    },
    onError: async (error) => {
      if (!(error instanceof HttpError) || error.status !== 409) return
      const result = await sections.refetch()
      if (!result.isSuccess || !item || !dialog.value || section.value !== item) return
      const latest = result.data.find((row) => row.id === item.id)
      if (!latest || latest.revision === item.revision) return
      if (archive.value && latest.status !== item.status) {
        // Another administrator already applied this toggle. Never offer its inverse as a retry.
        dialog.value = false
        return
      }
      // Keep local edits, but don't resubmit stale values for untouched fields.
      for (const lang of new Set([...Object.keys(names.value), ...Object.keys(latest.names)])) {
        if ((names.value[lang] ?? '') === (item.names[lang] ?? '')) names.value[lang] = latest.names[lang] ?? ''
      }
      if (nav.value === (item.nav_group ?? '')) nav.value = latest.nav_group ?? ''
      if (sort.value === item.sort_order) sort.value = latest.sort_order
      section.value = latest
    },
  })
}
</script>

<template>
  <div class="grid min-w-0 gap-4">
    <Alert v-if="sections.error.value" type="error" :message="errorText(sections.error.value)" />
    <Card :title="t('wiki.section')" size="small">
      <template #extra
        ><Button type="primary" @click="edit()">{{
          t('catalog.create', { kind: t('wiki.section') })
        }}</Button></template
      >
      <div
        v-for="item in sections.data.value"
        :key="item.id"
        class="flex flex-wrap items-center justify-between gap-3 py-2"
      >
        <div class="min-w-0 break-words">
          <strong>{{ item.names[locale] || item.names['zh-CN'] }} · {{ item.slug }}</strong>
          <Tag>{{ t('wiki.' + item.status) }}</Tag>
          <div>{{ item.nav_group }} · {{ t('catalog.order') }} {{ item.sort_order }}</div>
          <span v-for="state in ['new', 'published', 'hidden', 'removed'] as const" :key="state" class="me-3">
            {{ t('wiki.state.' + state) }} {{ item[`${state}_count` as const] }}
          </span>
        </div>
        <Space>
          <Button @click="edit(item)">{{ t('page.common.edit') }}</Button>
          <Button @click="edit(item, true)">{{
            t(item.status === 'active' ? 'wiki.archive' : 'wiki.enable')
          }}</Button>
        </Space>
      </div>
    </Card>
    <WikiPlacement
      v-if="sections.data.value"
      :school="school"
      :sections="sections.data.value"
      :route-code="routeCode"
      @changed="sections.refetch()"
    />
    <Modal
      v-if="dialog"
      open
      :title="title"
      :footer="null"
      :mask-closable="false"
      @cancel="!write.isPending.value && (dialog = false)"
    >
      <form class="grid gap-3" @submit.prevent="save">
        <strong v-if="section">{{ section.slug }}</strong>
        <template v-if="!archive">
          <label v-if="!section"
            >{{ t('catalog.slug')
            }}<Input v-model:value="slug" name="slug" required pattern="[a-z0-9][a-z0-9\-]{0,63}"
          /></label>
          <label v-for="(_, language) in names" :key="language"
            >{{ t('catalog.name') }} · {{ language }}
            <Input
              v-model:value="names[language]"
              :name="language"
              :required="language === 'zh-CN'"
              :maxlength="200"
            />
          </label>
          <label>{{ t('wiki.nav') }}<Input v-model:value="nav" name="nav_group" :maxlength="64" /></label>
          <label
            >{{ t('catalog.order') }} <InputNumber v-model:value="sort" name="sort_order" :precision="0"
          /></label>
        </template>
        <ReasonInput v-model="reason" />
        <Alert
          v-if="write.error.value"
          role="alert"
          type="error"
          :message="
            conflict && archive && section?.status === 'active'
              ? t('wiki.nonempty')
              : errorText(write.error.value)
          "
        />
        <Button html-type="submit" type="primary" :loading="write.isPending.value">{{ title }}</Button>
      </form>
    </Modal>
  </div>
</template>
