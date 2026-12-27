<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, InputNumber, Modal, Select } from 'ant-design-vue'
import { HttpError, type components } from '@stuhelper/client-core'
import { useErrorText, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

type Schema = components['schemas']
const props = defineProps<{ school: string; routeCode?: string; sections: Schema['WikiSectionInfo'][] }>()
const emit = defineEmits<{ changed: [] }>()
const { principal } = useRuntime()
const { t, locale } = useI18n()
const errorText = useErrorText()
const school = props.school
const code = ref('')
const selected = ref('')
const confirm = ref(false)
const form = reactive({ section_id: '', campus_id: '', parent_id: '', sort_order: 0, reason: '' })
const schools = useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data!)
const campuses = computed(() => schools.data.value?.find((s) => s.slug === school)?.campuses ?? [])
const tree = useScopedQuery(
  'admin-wiki-tree',
  async (api) =>
    (await api().GET('/api/v1/schools/{school}/wiki/tree', { params: { path: { school } } })).data!,
  () => school,
)
const lookup = useScopedQuery(
  'wiki-placement',
  async (api) =>
    selected.value
      ? (
          await api().GET('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/placement', {
            params: { path: { school, short_code: selected.value } },
          })
        ).data!
      : null,
  () => [school, selected.value],
  { refetchOnWindowFocus: false },
)
const page = computed(() =>
  lookup.error.value || lookup.isFetching.value || code.value !== selected.value
    ? undefined
    : lookup.data.value,
)
watch(page, (p) => {
  confirm.value = false
  if (p)
    Object.assign(form, {
      section_id: p.section_id,
      campus_id: p.campus_id ?? '',
      parent_id: p.parent_id ?? '',
      sort_order: p.sort_order,
      reason: '',
    })
})
const impact = computed(() =>
  t('wiki.impact', { direct: page.value?.visible_direct_children, total: page.value?.visible_descendants }),
)
type Write =
  | { short_code: string; move: Schema['MoveInputBody'] }
  | { short_code: string; remove: Schema['WikiExpected'] }
const write = useScopedMutation<Write>(async (http, input, key) => {
  const params = { path: { school, short_code: input.short_code }, header: { 'Idempotency-Key': key } }
  if ('move' in input)
    await http
      .api()
      .POST('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/move', { params, body: input.move })
  else
    await http
      .api()
      .POST('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/remove', { params, body: input.remove })
})
const busy = write.isPending
const denied = computed(
  () => busy.value || !page.value || (!principal.value?.is_super_admin && !form.reason.trim()),
)
function select() {
  if (busy.value || !/^[1-9]\d{9}$/.test(code.value)) return
  write.reset()
  if (selected.value === code.value) void lookup.refetch()
  else selected.value = code.value
}
watch(() => props.routeCode, (value) => {
  code.value = selected.value = value ?? ''
}, { immediate: true })
function choose(value: unknown) {
  if (typeof value !== 'string') return
  code.value = value
  select()
}
function apply(remove = false) {
  if (!page.value || denied.value || (remove && !confirm.value)) return
  const common = { expected_page_revision: page.value.revision, reason: form.reason.trim() }
  const short_code = selected.value
  write.mutate(
    remove
      ? { short_code, remove: common }
      : {
          short_code,
          move: {
            ...common,
            section_id: form.section_id,
            campus_id: form.campus_id || undefined,
            parent_id: form.parent_id || undefined,
            sort_order: form.sort_order ?? 0,
          },
        },
    {
      onSuccess: () => {
        emit('changed')
        void lookup.refetch()
        void tree.refetch()
      },
      onError: (error) => {
        if (remove && error instanceof HttpError && error.status === 409) void lookup.refetch()
      },
      onSettled: () => {
        confirm.value = false
      },
    },
  )
}
</script>

<template>
  <Card :title="t('wiki.move')" size="small">
    <form class="mb-3 flex flex-wrap gap-2" @submit.prevent="select">
      <Select
        data-testid="wiki-quick-select" class="w-64 max-w-full" show-search option-filter-prop="label" :disabled="busy"
        :placeholder="t('wiki.browse')" :aria-label="t('wiki.browse')"
        :value="code === selected && code ? code : undefined"
        :options="tree.isFetching.value || tree.error.value ? [] : (tree.data.value?.pages ?? []).map(p => ({ value: p.short_code, label: p.title + ' · ' + p.short_code }))"
        @select="choose"
      />
      <Input
        v-model:value="code"
        name="short_code"
        class="max-w-56"
        :placeholder="t('wiki.code')"
        :maxlength="10"
        :disabled="busy"
      />
      <Button html-type="submit" :disabled="busy">{{ t('wiki.lookup') }}</Button>
    </form>
    <Alert v-if="lookup.error.value" type="error" :message="errorText(lookup.error.value)" />
    <Alert
      v-if="write.error.value"
      type="error"
      role="alert"
      :message="
        write.error.value instanceof HttpError && write.error.value.status === 409
          ? t(write.variables.value && 'remove' in write.variables.value ? 'wiki.conflict' : 'wiki.movingConflict')
          : errorText(write.error.value)
      "
    />
    <form v-if="page" class="grid min-w-0 gap-3" @submit.prevent="apply()">
      <strong>{{ selected }} · {{ t('wiki.state.' + page.state) }} · {{ impact }}</strong>
      <template v-if="page.state !== 'removed'">
        <Select
          data-testid="wiki-destination"
          v-model:value="form.section_id"
          :aria-label="t('wiki.section')"
          :options="
            sections
              .filter((s) => s.status === 'active')
              .map((s) => ({ value: s.id, label: s.names[locale] || s.names['zh-CN'] }))
          "
        />
        <Select
          v-model:value="form.campus_id"
          :aria-label="t('catalog.campus')"
          :options="[
            { value: '', label: t('wiki.schoolWide') },
            ...campuses.map((c) => ({ value: c.id, label: c.name })),
          ]"
        />
        <Select
          v-model:value="form.parent_id"
          :aria-label="t('wiki.parent')"
          show-search
          option-filter-prop="label"
          :options="[
            { value: '', label: t('wiki.parent') + ' · —' },
            ...(tree.data.value?.pages ?? [])
              .filter((p) => p.id !== page?.id)
              .map((p) => ({ value: p.id, label: p.title + ' · ' + p.short_code })),
          ]"
        />
        <label
          >{{ t('catalog.order') }}
          <InputNumber v-model:value="form.sort_order" :precision="0" name="sort_order"
        /></label>
        <ReasonInput v-model="form.reason" />
        <Button type="primary" html-type="submit" :disabled="denied">{{ t('wiki.move') }}</Button>
        <Button danger :disabled="denied" @click="confirm = true">{{ t('wiki.remove') }}</Button>
      </template>
    </form>
    <Modal
      v-if="confirm && page"
      open
      :title="t('wiki.remove')"
      :footer="null"
      @cancel="!busy && (confirm = false)"
    >
      <p>{{ selected }} · {{ impact }}</p>
      <Alert type="warning" :message="t('wiki.permanent')" />
      <Button class="mt-3" type="primary" danger :loading="busy" @click="apply(true)">{{
        t('wiki.remove')
      }}</Button>
    </Modal>
  </Card>
</template>
