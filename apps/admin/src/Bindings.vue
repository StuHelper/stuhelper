<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import { covers, useFilter } from './scope'
import ReasonInput from './ReasonInput.vue'
import ScopeFilter from './ScopeFilter.vue'
import ScopeTags from './ScopeTags.vue'
import BindingForm from './BindingForm.vue'

const { t } = useI18n()
const { principal } = useRuntime()
const filter = useFilter()
const manages = (scope: typeof filter.value) =>
  principal.value?.is_super_admin ||
  principal.value?.grants.some(
    (g) => g.permission === 'platform.bindings.manage' && covers(g, scope),
  )
const { data, error, refetch } = useScopedQuery(
  'bindings',
  async (api) =>
    (await api().GET('/api/v1/admin/bindings', { params: { query: filter.value } })).data ?? [],
  () => filter.value,
)
const { data: roles, error: roleError } = useScopedQuery(
  'assignable-roles',
  async (api) => {
    if (!manages(filter.value)) return []
    return (
      (await api().GET('/api/v1/admin/assignable-roles', { params: { query: filter.value } }))
        .data ?? []
    )
  },
  () => filter.value,
)
const removing = ref<components['schemas']['BindingsRow']>()
const reason = ref('')
watch(filter, () => {
  removing.value = undefined
})
const revoke = useScopedMutation<string>(async (http, id) => {
  await http.api().DELETE('/api/v1/admin/bindings/{id}', {
    params: { path: { id } },
    body: { reason: reason.value.trim() || undefined },
  })
  removing.value = undefined
  await refetch()
})
function startRevoke(item: components['schemas']['BindingsRow']) {
  removing.value = item
  reason.value = ''
  revoke.reset()
}
</script>
<template>
  <ScopeFilter v-model="filter" />
  <BindingForm
    v-if="manages(filter) && roles"
    :roles="roles"
    :key="JSON.stringify(filter)"
    :scope="filter"
    :reload="refetch"
  />
  <Alert v-if="error || roleError" type="error" :message="t(errorKey(error ?? roleError))" />
  <Card v-if="removing">
    <form class="stack" @submit.prevent="revoke.mutate(removing.id)">
      <strong>
        {{ t('bindings.revoke') }} · {{ removing.username }} · {{ removing.role_code }}
      </strong>
      <ScopeTags :scope="removing" />
      <ReasonInput v-model="reason" />
      <Alert v-if="revoke.error.value" type="error" :message="t(errorKey(revoke.error.value))" />
      <div class="row">
        <Button danger type="primary" html-type="submit" :loading="revoke.isPending.value">
          {{ t('bindings.confirm') }}
        </Button>
        <Button :disabled="revoke.isPending.value" @click="removing = undefined">
          {{ t('common.cancel') }}
        </Button>
      </div>
    </form>
  </Card>
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>{{ t('auth.username') }}</th>
          <th>{{ t('bindings.name') }}</th>
          <th>{{ t('roles.code') }}</th>
          <th>{{ t('scope.title') }}</th>
          <th>{{ t('common.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in data" :key="item.id">
          <td>{{ item.username }}</td>
          <td>{{ item.display_name }}</td>
          <td>{{ item.role_code }}</td>
          <td><ScopeTags :scope="item" /></td>
          <td>
            <Button
              v-if="manages(item) && roles?.some((r) => r.id === item.role_id)"
              danger
              :disabled="!!removing"
              @click="startRevoke(item)"
            >
              {{ t('bindings.revoke') }}
            </Button>
          </td>
        </tr>
      </tbody>
    </table>
    <p v-if="data && !data.length">{{ t('bindings.empty') }}</p>
  </div>
</template>
