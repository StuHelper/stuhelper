<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Modal, Table, Tag } from 'ant-design-vue'
import { useBindings, type Binding } from './api'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { useErrorText, useRuntime, errorCode } from '@stuhelper/vue-core'
import { covers, useFilter } from '../../shared/scope'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import ScopeFilter from './ScopeFilter.vue'
import ScopeTags from './ScopeTags.vue'
import BindingForm from './BindingForm.vue'

const { t } = useI18n()
const { principal } = useRuntime()
const filter = useFilter()
const filterDirty = ref(false)
const manages = (scope: typeof filter.value) =>
  principal.value?.is_super_admin ||
  !!principal.value?.grants.some(
    (g) => g.permission === 'platform.bindings.manage' && covers(g, scope),
  )
const { list, assignable, revoke } = useBindings(() => filter.value, manages)
const { data, error, refetch } = list
const { data: roles, error: roleError } = assignable
const columns = computed(() => [
  { key: 'username', dataIndex: 'username', title: t('auth.username') },
  { key: 'name', dataIndex: 'display_name', title: t('bindings.name') },
  { key: 'role', title: t('page.access.role') },
  { key: 'scope', title: t('page.access.scope') },
  { key: 'action', title: t('page.common.operation') },
])
const removing = ref<Binding>()
const reason = ref('')
watch(
  () => [filter.value.school, filter.value.campus, filter.value.module, filter.value.group_id],
  () => {
    removing.value = undefined
  },
)
function submit() {
  if (!removing.value || revoke.isPending.value) return
  revoke.mutate(
    { id: removing.value.id, reason: reason.value.trim() || undefined },
    {
      onSuccess: () => {
        removing.value = undefined
      },
    },
  )
}
function startRevoke(item: Binding) {
  removing.value = item
  reason.value = ''
  revoke.reset()
}
const errorText = useErrorText()
</script>
<template>
  <AdminPage :title="t('bindings.title')" :description="t('page.access.intro')">
    <div class="flex flex-col gap-4">
      <Card :bordered="false"
        ><ScopeFilter v-model="filter" @update:dirty="filterDirty = $event"
      /></Card>
      <BindingForm
        v-if="manages(filter) && roles"
        :roles="roles"
        :scope="filter"
        :blocked="filterDirty"
        :reload="refetch"
      />
      <Alert v-if="roleError && !error" type="error" :message="errorText(roleError)" />
      <Modal
        :open="!!removing"
        :title="
          removing ? `${t('bindings.revoke')} · ${removing.username} · ${removing.role_code}` : ''
        "
        :footer="null"
        :mask-closable="false"
        @cancel="!revoke.isPending.value && (removing = undefined)"
      >
        <form v-if="removing" class="flex flex-col gap-3" @submit.prevent="submit">
          <ScopeTags :scope="removing" />
          <ReasonInput v-model="reason" />
          <Alert
            v-if="revoke.error.value"
            type="error"
            :message="errorText(revoke.error.value)"
          />
          <div class="flex gap-2">
            <Button danger type="primary" html-type="submit" :loading="revoke.isPending.value">
              {{ t('bindings.confirm') }}
            </Button>
            <Button :disabled="revoke.isPending.value" @click="removing = undefined">
              {{ t('common.cancel') }}
            </Button>
          </div>
        </form>
      </Modal>
      <Card :bordered="false" :title="t('page.access.administrator')">
        <LoadState
          :status="error ? 'error' : data ? 'ready' : 'loading'"
          :error="error ? errorCode(error) : ''"
          @retry="refetch()"
        >
          <Table
            :columns="columns"
            :data-source="data"
            :pagination="false"
            row-key="id"
            size="small"
            :scroll="{ x: 720 }"
            :locale="{ emptyText: t('bindings.empty') }"
          >
            <template #bodyCell="{ column, record }">
              <Tag v-if="column.key === 'role'" color="blue">{{ record.role_code }}</Tag>
              <ScopeTags v-else-if="column.key === 'scope'" :scope="record as Binding" />
              <Button
                v-else-if="column.key === 'action' && record.can_revoke"
                type="link"
                danger
                size="small"
                @click="startRevoke(record as Binding)"
                >{{ t('bindings.revoke') }}</Button
              >
            </template>
          </Table>
        </LoadState>
      </Card>
    </div>
  </AdminPage>
</template>
