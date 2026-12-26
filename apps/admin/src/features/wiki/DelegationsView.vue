<script setup lang="ts">
import { computed, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Drawer, Input, Modal, Select, Table, Tag } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import {
  errorCode, useErrorText, useRuntime, useSchoolScope, useScopedMutation, useScopedQuery,
} from '@stuhelper/vue-core'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import { covers } from '../../shared/scope'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

type Schema = components['schemas']
type Binding = Schema['WikiDelegation']
type Request = Schema['WikiDelegationRequest']
type Template = Request['template']
const { t, locale } = useI18n()
const { principal, sessionEpoch, denialEpoch, client } = useRuntime()
const errorText = useErrorText()
const school = useSchoolScope()
const templateFilter = ref<Template>()
const sectionFilter = ref<string>()
const path = '/api/v1/admin/schools/{school}/wiki/delegations'
const query = 'admin-wiki-delegations'
const { data, error, refetch } = useScopedQuery(
  query,
  async (api) => school.value ? (await api().GET(path, {
    params: {
      path: { school: school.value },
      query: { template: templateFilter.value, section_id: sectionFilter.value },
    },
  })).data! : null,
  () => [school.value, templateFilter.value, sectionFilter.value],
)
const schools = useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data!)
const campuses = computed(() => {
  const items = schools.data.value?.find((s) => s.slug === school.value)?.campuses ?? []
  return [{ value: '', label: t('wiki.schoolWide') }, ...items.map((c) => ({ value: c.slug, label: c.name }))]
    .filter(({ value }) => principal.value?.grants.some((g) =>
      g.permission === 'wiki.delegate' && covers(g, {
        school: school.value, campus: value || '*', module: 'wiki', group_id: '*',
      }),
    ))
})
function campusName(code: string) {
  return campuses.value.find((c) => c.value === (code === '*' ? '' : code))?.label ?? code
}
function sectionName(names: Record<string, string>, slug: string) {
  return names[locale.value] || names['zh-CN'] || slug
}
function templateName(template: Template) {
  return template === 'section_moderator' ? t('wiki.moderatorTemplate') : t('wiki.editorTemplate')
}
const templates = computed(() => data.value?.templates.map((item) => ({
  value: item.template, label: templateName(item.template),
})) ?? [])
const sections = computed(() => data.value?.sections.map((s) => ({
  value: s.id, label: sectionName(s.names, s.slug),
})) ?? [])
const columns = computed(() => [
  { key: 'target', title: t('users.username') },
  { key: 'template', title: t('wiki.template') },
  { key: 'section', title: t('wiki.section') },
  { key: 'campus', title: t('catalog.campus') },
  { key: 'actions', title: t('page.common.operation') },
])
const editing = ref(false)
const removing = ref<Binding>()
const username = ref('')
const template = ref<Template>()
const selected = ref<string[]>([])
const campus = ref('')
const reason = ref('')
const notice = ref('')
const denied = ref(false)
const permissions = computed(() => data.value?.templates.find((item) => item.template === template.value)?.permissions)
const preview = useScopedMutation<{ school: string; body: Request }, Schema['WikiDelegationPreview']>(
  async (http, input) => (await http.api().POST('/api/v1/admin/schools/{school}/wiki/delegations/preview', {
    params: { path: { school: input.school } }, body: input.body,
  })).data!,
)
const plan = preview.data
const grant = useScopedMutation<{ school: string; body: Schema['CreateDelegationsInputBody'] }, number>(
  async (http, input, key) => (await http.api().POST(path, {
    params: { path: { school: input.school }, header: { 'Idempotency-Key': key } }, body: input.body,
  })).data!.created_bindings.length,
)
const revoke = useScopedMutation<{ school: string; body: Schema['RevokeDelegationInputBody'] }, number>(
  async (http, input, key) => {
    const result = await http.api().POST('/api/v1/admin/schools/{school}/wiki/delegations/revoke', {
      params: { path: { school: input.school }, header: { 'Idempotency-Key': key } }, body: input.body,
    })
    return new Set(result.data!.remaining_bindings.map((row) => row.section_id)).size
  },
)
const pending = computed(() => grant.isPending.value || revoke.isPending.value)
const needsReason = computed(() => !principal.value?.is_super_admin && !reason.value.trim())
const valid = computed(() =>
  !!template.value && /^[a-z][a-z0-9_]{2,31}$/.test(username.value.trim()) &&
  selected.value.length > 0 && selected.value.length <= 50 &&
  campuses.value.some((c) => c.value === campus.value),
)
function request(): Request {
  return {
    username: username.value.trim(), template: template.value!,
    campus: campus.value || undefined, section_ids: [...selected.value],
  }
}
function clearPlan() {
  preview.reset()
  grant.reset()
  reason.value = ''
}
watch([username, template, selected, campus], clearPlan, { deep: true, flush: 'sync' })
watch(campuses, (options) => {
  if (editing.value && !options.some((c) => c.value === campus.value)) {
    campus.value = options[0]?.value ?? ''
  }
})
function close() {
  editing.value = false
  denied.value = false
  removing.value = undefined
  selected.value = []
  username.value = ''
  template.value = undefined
  campus.value = ''
  clearPlan()
  revoke.reset()
}
function reset() {
  close()
  notice.value = ''
  sectionFilter.value = undefined
  templateFilter.value = undefined
}
watch([school, sessionEpoch], reset, { flush: 'sync' })
// Never retain another user's details across a denial. Keep the operator's
// selection so a narrower scope can be previewed after session confirmation.
watch(denialEpoch, () => {
  notice.value = ''
  if (!editing.value && !removing.value) return
  if (editing.value) clearPlan()
  else close()
  denied.value = true
}, { flush: 'sync' })
watch(() => JSON.stringify(principal.value?.grants), () => {
  if (plan.value || removing.value) close()
}, { flush: 'sync' })
onDeactivated(reset)
function open(binding?: Binding) {
  close()
  notice.value = ''
  if (binding) removing.value = binding
  else {
    campus.value = campuses.value[0]?.value ?? ''
    template.value = templateFilter.value ?? templates.value[0]?.value
    editing.value = true
  }
}
function inspect() {
  if (!valid.value || pending.value || preview.isPending.value) return
  denied.value = false
  clearPlan()
  preview.mutate({ school: school.value, body: request() })
}
function refresh(message: string) {
  close()
  notice.value = message
  void client.invalidateQueries({ queryKey: [query] })
  void client.invalidateQueries({ queryKey: ['bindings'] })
}
function submit() {
  if (pending.value || needsReason.value || !valid.value || !plan.value?.to_create.length) return
  grant.mutate({ school: school.value, body: { ...request(), reason: reason.value.trim() } }, {
    onSuccess: (count) => refresh(t('wiki.granted', { count })),
  })
}
function confirmRevoke() {
  const row = removing.value
  if (!row?.can_revoke || pending.value || needsReason.value) return
  revoke.mutate({ school: school.value, body: { binding_id: row.id, reason: reason.value.trim() } }, {
    onSuccess: (count) => refresh(t('wiki.remaining', { username: row.username, count })),
  })
}
</script>

<template>
  <AdminPage :title="t('wiki.delegationsTitle')" :description="t('wiki.delegationsIntro')">
    <template #extra>
      <Button type="primary" :disabled="!data || !campuses.length" @click="open()">
        {{ t('wiki.newDelegation') }}
      </Button>
    </template>
    <Alert v-if="!school" type="info" :message="t('wiki.delegationSchool')" />
    <div v-else class="grid min-w-0 gap-3">
      <Alert v-if="denied && !editing" role="alert" type="error" :message="t('error.forbidden')" />
      <Alert v-if="notice" role="status" type="success" :message="notice" />
      <Alert v-if="schools.error.value" type="error" :message="errorText(schools.error.value)">
        <template #action><Button @click="schools.refetch()">{{ t('page.common.reloadCampus') }}</Button></template>
      </Alert>
      <Card :bordered="false">
        <div class="mb-3 flex flex-wrap gap-2">
          <Select v-model:value="templateFilter" class="min-w-48" allow-clear data-testid="filter-template"
            :options="templates" :aria-label="t('wiki.template')" :placeholder="t('wiki.template')" />
          <Select v-model:value="sectionFilter" class="min-w-48" allow-clear show-search option-filter-prop="label"
            data-testid="filter-section" :options="sections" :aria-label="t('wiki.section')" :placeholder="t('wiki.section')" />
        </div>
        <LoadState :status="error ? 'error' : data ? 'ready' : 'loading'" :error="error ? errorCode(error) : ''"
          :empty="!data?.bindings.length" :empty-text="t('bindings.empty')" @retry="refetch()">
          <Table :columns="columns" :data-source="data?.bindings" row-key="id" size="small" :scroll="{ x: 650 }">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'target'">{{ record.display_name }} (@{{ record.username }})</template>
              <Tag v-else-if="column.key === 'template'" :title="record.role_code">{{ templateName(record.template) }}</Tag>
              <template v-else-if="column.key === 'section'">{{ sectionName(record.section_names, record.section_slug) }}</template>
              <template v-else-if="column.key === 'campus'">{{ campusName(record.campus) }}</template>
              <Button v-else-if="column.key === 'actions' && record.can_revoke" danger type="link"
                @click="open(record as Binding)">{{ t('wiki.revoke') }}</Button>
            </template>
          </Table>
        </LoadState>
      </Card>
    </div>
    <Drawer :title="t('wiki.newDelegation')" :open="editing" :width="520" destroy-on-close
      :mask-closable="false" @close="!pending && close()">
      <form v-if="editing" class="grid gap-4" @submit.prevent="submit">
        <label class="grid gap-1">{{ t('auth.username') }}
          <Input v-model:value="username" name="username" autocomplete="off" :maxlength="32" :disabled="pending" />
        </label>
        <div class="grid gap-1">
          <label for="delegation-template">{{ t('wiki.template') }}</label>
          <Select @keydown.esc="stopExpandedSelectEscape" id="delegation-template" v-model:value="template" data-testid="grant-template"
            :options="templates" :disabled="pending" />
          <div>
            <Tag v-for="permission in permissions" :key="permission" :title="permission">
              {{ t('permission.' + permission) }} · {{ permission }}
            </Tag>
          </div>
        </div>
        <div class="grid gap-1">
          <label for="delegation-campus">{{ t('catalog.campus') }}</label>
          <Select @keydown.esc="stopExpandedSelectEscape" id="delegation-campus" v-model:value="campus" :options="campuses" :disabled="pending" />
        </div>
        <div class="grid gap-1">
          <label for="delegation-sections">{{ t('wiki.pickSections') }}</label>
          <Select @keydown.esc="stopExpandedSelectEscape" id="delegation-sections" v-model:value="selected" mode="multiple" option-filter-prop="label"
            data-testid="grant-sections" :options="sections" :virtual="false" :disabled="pending" />
        </div>
        <Button :loading="preview.isPending.value" :disabled="!valid || pending" @click="inspect">
          {{ t('wiki.previewDelegation') }}
        </Button>
        <Alert v-if="denied" role="alert" type="error" :message="t('error.forbidden')" />
        <Alert v-else-if="preview.error.value" type="error" :message="errorText(preview.error.value)" />
        <section v-if="plan" class="grid gap-2" data-testid="delegation-preview">
          <strong>{{ plan.target.display_name }} (@{{ plan.target.username }})</strong>
          <div v-for="group in [
            { title: t('wiki.toCreate'), items: plan.to_create },
            { title: t('wiki.alreadyGranted'), items: plan.already_granted },
            { title: t('wiki.existingBindings'), items: plan.existing_bindings },
          ]" :key="group.title">
            <b>{{ group.title }} ({{ group.items.length }})</b>
            <div v-for="item in group.items" :key="[item.template, item.section_id, item.campus].join('/')">
              {{ sectionName(item.section_names, item.section_slug) }} · {{ campusName(item.campus) }} · {{ templateName(item.template) }}
            </div>
          </div>
          <template v-if="plan.to_create.length">
            <ReasonInput v-model="reason" />
            <Alert v-if="grant.error.value" type="error" :message="errorText(grant.error.value)" />
            <Button type="primary" html-type="submit" :loading="pending" :disabled="needsReason">
              {{ t('wiki.confirmGrant') }}
            </Button>
          </template>
        </section>
      </form>
    </Drawer>
    <Modal :open="!!removing" :title="t('wiki.revoke')" :footer="null" :mask-closable="false"
      @cancel="!pending && close()">
      <form v-if="removing" class="grid gap-3" @submit.prevent="confirmRevoke">
        <strong>{{ removing.display_name }} (@{{ removing.username }})</strong>
        <p>{{ templateName(removing.template) }} · {{ sectionName(removing.section_names, removing.section_slug) }} · {{ campusName(removing.campus) }}</p>
        <ReasonInput v-model="reason" />
        <Alert v-if="revoke.error.value" type="error" :message="errorText(revoke.error.value)" />
        <Button type="primary" danger html-type="submit" :loading="pending" :disabled="needsReason">{{ t('bindings.confirm') }}</Button>
      </form>
    </Modal>
  </AdminPage>
</template>
