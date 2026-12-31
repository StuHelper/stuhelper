<script setup lang="ts">
import AppSelect from '../../shared/ui/AppSelect.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { errorCode, useErrorText, useRuntime, useScopedMutation, useScopedPages } from '@stuhelper/vue-core'
import { VIOLATION_CATEGORIES } from '@stuhelper/client-core'
import type { Schema } from '../../shared/school'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { workState } from './api'
const props = defineProps<{ school: string; page?: Schema['WikiPage'] }>()
const { t } = useI18n()
const { sessionEpoch, denialEpoch } = useRuntime()
const errorText = useErrorText()
const open = ref(false)
const reason = ref('')
const category = ref('')
const sent = ref(false)
const list = useScopedPages<Schema['WikiReports']>({
  name: 'wiki-reports',
  args: () => props.school,
  enabled: () => open.value,
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/schools/{school}/wiki/me/reports', {
        params: { path: { school: props.school }, query: { cursor } },
      })
    ).data!,
})
const items = computed(() => list.data.value?.pages.flatMap((page) => page.items))
const send = useScopedMutation<Schema['ReportInputBody']>(async (http, body, key) => {
  await http.api().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/reports', {
    params: {
      path: { school: props.school, short_code: props.page!.short_code },
      header: { 'Idempotency-Key': key },
    },
    body,
  })
})
function submit() {
  if (!props.page || !category.value || !reason.value.trim() || send.isPending.value) return
  send.mutate(
    { category: category.value, reason: reason.value.trim(), revision_id: props.page.revision.id },
    {
      onSuccess: () => {
        sent.value = true
        reason.value = ''
        void list.refetch()
      },
    },
  )
}
function close() {
  open.value = false
  sent.value = false
  reason.value = category.value = ''
  send.reset()
}
watch([sessionEpoch, denialEpoch], close, { flush: 'sync' })
</script>
<template>
  <button type="button" class="btn btn-sm" @click="open = true">
    {{ t(page ? 'wiki.report' : 'wiki.reports') }}
  </button>
  <ErrorNotice v-if="!open && list.error.value" :code="errorCode(list.error.value)" @retry="open = true; list.refetch()" />
  <SheetDialog
    :open="open"
    :title="t(page ? 'wiki.report' : 'wiki.reports')"
    @close="!send.isPending.value && close()"
  >
    <form v-if="page && !sent" class="stack" @submit.prevent="submit">
      <strong
        >{{ page.revision.title }} · {{ t('wiki.version', { version: page.revision.version_no }) }}</strong
      >
      <label class="field"
        >{{ t('violation.label') }}
        <AppSelect v-model="category" name="category" class="input" required>
          <option value="">{{ t('common.choose') }}</option>
          <option v-for="value in VIOLATION_CATEGORIES" :key="value" :value="value">
            {{ t('violation.categories.' + value + '.name') }}
          </option>
        </AppSelect>
      </label>
      <label class="field"
        >{{ t('academic.review.reason')
        }}<textarea v-model="reason" class="input" name="reason" required maxlength="500" />
      </label>
      <p v-if="send.error.value" role="alert">{{ errorText(send.error.value) }}</p>
      <button
        class="btn btn-primary"
        type="submit"
        :disabled="send.isPending.value || !category || !reason.trim()"
      >
        {{ t('common.submit') }}
      </button>
    </form>
    <h3 v-if="page">{{ t('wiki.reports') }}</h3>
    <p v-if="list.error.value" role="alert">{{ errorText(list.error.value) }}</p>
    <p v-else-if="list.isPending.value">{{ t('common.loading') }}</p>
    <p v-else-if="!items?.length">{{ t('common.empty') }}</p>
    <p v-for="item in items" :key="item.id" class="wrap">
      {{ item.ticket_no }} · {{ item.title || t('wiki.unavailable') }} · {{ t(workState(item)) }}
    </p>
    <button
      v-if="list.hasNextPage.value"
      class="btn"
      :disabled="list.isFetching.value"
      @click="list.fetchNextPage()"
    >
      {{ t('common.loadMore') }}
    </button>
  </SheetDialog>
</template>
