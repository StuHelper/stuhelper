<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useScopedMutation, errorKey } from '@stuhelper/vue-core'
import { mine } from './api'
import type { Schema } from '../academic/api'
const { t } = useI18n()
const offset = ref(0)
const { data, error, refetch } = mine(
  () => undefined,
  () => offset.value,
)
const dialog = ref<HTMLDialogElement>(),
  appeal = ref<Schema['Resource']>(),
  reason = ref('')
const change = useScopedMutation<{ item: Schema['Resource']; action: string; reason?: string }>(
  async (http, { item, action, reason }, key) => {
    const params = { path: { id: item.id }, header: { 'Idempotency-Key': key } }
    const body = { expected_revision: item.revision }
    if (action === 'appeal')
      await http.api().POST('/api/v1/resources/{id}/requests', {
        params,
        body: { kind: 'appeal', reason: reason! },
      })
    else if (action === 'delete')
      await http.api().DELETE('/api/v1/resources/{id}', { params, body })
    else await http.api().POST('/api/v1/resources/{id}/withdraw', { params, body })
    dialog.value?.close()
    await refetch()
  },
)
</script>
<template>
  <div class="resources">
    <header class="line split">
      <h1>{{ t('resources.mine') }}</h1>
      <RouterLink class="btn btn-primary" to="/resources/new">{{ t('resources.new') }}</RouterLink>
    </header>
    <p v-if="error || change.error.value" role="alert">
      {{ t(errorKey(error || change.error.value)) }}
    </p>
    <p v-if="data && !data.length">{{ t('common.empty') }}</p>
    <article v-for="r in data" :key="r.id" class="card stack">
      <h2>{{ r.version.title }}</h2>
      <p>
        {{ r.course_name }} ·
        {{
          t(
            'resources.' +
              (r.version.state === 'rejected' && r.state === 'draft' ? 'rejected' : r.state),
          )
        }}
        · {{ r.version.version_no }}
      </p>
      <p v-if="r.version.decision_reason">{{ r.version.decision_reason }}</p>
      <div class="line">
        <RouterLink v-if="r.state === 'published'" class="btn" :to="'/resources/' + r.short_code">{{
          t('resources.title')
        }}</RouterLink>
        <RouterLink
          v-if="['draft', 'published'].includes(r.state) && r.version.state !== 'pending'"
          class="btn"
          :to="{ path: '/resources/' + r.short_code + '/edit', query: { school: r.school } }"
          >{{ t('resources.edit') }}</RouterLink
        >
        <button
          v-if="['pending', 'published', 'flagged'].includes(r.state)"
          class="btn"
          :disabled="change.isPending.value"
          @click="change.mutate({ item: r, action: 'withdraw' })"
        >
          {{ t('resources.withdraw') }}
        </button>
        <button
          v-if="r.state === 'draft'"
          class="btn btn-danger"
          :disabled="change.isPending.value"
          @click="change.mutate({ item: r, action: 'delete' })"
        >
          {{ t('resources.delete') }}
        </button>
        <button
          v-if="['hidden', 'removed'].includes(r.state)"
          class="btn"
          @click="
            () => {
              appeal = r
              reason = ''
              dialog?.showModal()
            }
          "
        >
          {{ t('resources.appeal') }}
        </button>
      </div>
    </article>
    <div class="line">
      <button v-if="offset" class="btn" @click="offset -= 50">{{ t('common.back') }}</button><button
        v-if="data?.length === 50"
        class="btn"
        @click="offset += 50"
      >
        {{ t('common.next') }}
      </button>
    </div>
    <dialog ref="dialog">
      <form
        v-if="appeal"
        class="stack"
        @submit.prevent="change.mutate({ item: appeal, action: 'appeal', reason })"
      >
        <h2>{{ t('resources.appeal') }}</h2>
        <label class="field"
          >{{ t('resources.reason') }}<textarea v-model="reason" required maxlength="500" /></label
        ><button class="btn btn-primary">{{ t('common.submit') }}</button
        ><button type="button" class="btn" @click="dialog?.close()">
          {{ t('common.cancel') }}
        </button>
      </form>
    </dialog>
  </div>
</template>
