<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Card,
  Drawer,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Table,
  Tag,
} from 'ant-design-vue'
import { isConflict } from '../../shared/editing'
import { useRoles, type Role } from './api'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import { useErrorText, useRuntime, errorCode } from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { covers, schoolScope } from '../../shared/scope'
const { t, te } = useI18n()
function permissionLabel(permission: string) {
  const key = 'permission.' + permission
  return te(key) ? t(key) : t('roles.permissions') + ' (?) · ' + permission
}
const { principal } = useRuntime()
const { list, save } = useRoles()
const { data, error, refetch } = list
const globalPermission = (permission: string) =>
  principal.value?.grants.some((g) => g.permission === permission && covers(g, schoolScope()))
const manage = computed(
  () => principal.value?.is_super_admin || globalPermission('platform.roles.manage'),
)
const options = computed(
  () =>
    data.value
      ?.find((r) => r.code === 'super_admin' && r.is_system)
      ?.permissions?.filter(
        (p) =>
          principal.value?.is_super_admin || (!p.startsWith('platform.') && globalPermission(p)),
      ) ?? [],
)
const draft = ref<Role>()
const deleting = ref(false)
const reason = ref('')
function edit(role?: Role, remove = false) {
  draft.value = role
    ? { ...role, permissions: [...(role.permissions ?? [])] }
    : { code: '', permissions: [], is_system: false, reserved: false, id: '', revision: 0 }
  deleting.value = remove
  reason.value = ''
  save.reset()
}
const columns = computed(() => [
  { key: 'name', title: t('page.access.role'), width: 180 },
  { key: 'capabilities', title: t('roles.permissions') },
  ...(manage.value ? [{ key: 'action', title: t('page.common.operation'), width: 110, fixed: 'right' as const }] : []),
])
function submit() {
  if (!draft.value || save.isPending.value) return
  save.mutate(
    { role: draft.value, reason: reason.value.trim() || undefined, deleting: deleting.value },
    {
      onSuccess: () => {
        draft.value = undefined
      },
      onError(err) {
        if (isConflict(err)) void refetch()
      },
    },
  )
}
function close() {
  if (!save.isPending.value) draft.value = undefined
}
const errorText = useErrorText()
</script>
<template>
  <AdminPage :title="t('roles.title')" :description="t('page.access.intro')">
    <Card :bordered="false" :title="t('page.access.templates')">
      <template #extra>
        <Button v-if="manage && options.length && !draft" @click="edit()">{{
          t('roles.create')
        }}</Button>
      </template>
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
          :scroll="{ x: 640 }"
          :custom-row="(row: Role) => ({ class: 'role-row', 'data-testid': row.code })"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'name'"
              ><b>{{ record.code }}</b>
              <Tag v-if="record.is_system" color="blue">{{ t('roles.system') }}</Tag></template
            >
            <div v-else-if="column.key === 'capabilities'" class="flex min-w-0 flex-wrap gap-y-1">
              <Tag
                v-for="permission in record.permissions"
                :key="permission"
                class="max-w-full whitespace-normal! [overflow-wrap:anywhere]"
                :title="permission"
                >{{ permissionLabel(permission) }}</Tag
              >
            </div>
            <div
              class="flex max-w-22 flex-wrap"
              v-else-if="
                column.key === 'action' &&
                !record.is_system && !record.reserved &&
                manage &&
                !draft &&
                record.permissions?.every((p: string) => options.includes(p))
              "
            >
              <Button type="link" size="small" @click="edit(record as Role)">{{
                t('roles.edit')
              }}</Button>
              <Button type="link" size="small" danger @click="edit(record as Role, true)">{{
                t('roles.delete')
              }}</Button>
            </div>
          </template>
        </Table>
      </LoadState>
    </Card>
    <Drawer
      :open="!!(manage && draft && !deleting)"
      :width="560"
      :title="t(draft?.id ? 'roles.edit' : 'roles.create')"
      :mask-closable="false"
      destroy-on-close
      @close="close"
    >
      <Form v-if="draft && !deleting" layout="vertical" @submit.prevent="submit">
        <FormItem :label="t('roles.code')" required html-for="access-role-name">
          <Input
            id="access-role-name"
            v-model:value="draft.code"
            name="code"
            required
            pattern="[a-z][a-z0-9_]{0,63}"
          />
        </FormItem>
        <FormItem :label="t('roles.permissions')" required html-for="access-role-capabilities">
          <Select
            id="access-role-capabilities"
            :value="draft.permissions ?? []"
            mode="multiple"
            :virtual="false"
            option-filter-prop="label"
            :options="
              options.map((value) => ({ value, label: permissionLabel(value), title: value }))
            "
            @change="draft.permissions = $event as string[]"
            @keydown.esc="stopExpandedSelectEscape"
          />
        </FormItem>
        <ReasonInput v-model="reason" />
        <Alert v-if="save.error.value" type="error" :message="errorText(save.error.value)" />
        <Button
          class="mt-3"
          html-type="submit"
          type="primary"
          :disabled="!draft.permissions?.length"
          :loading="save.isPending.value"
          >{{ t('policies.save') }}</Button
        >
      </Form>
    </Drawer>
    <Modal
      :open="!!(manage && draft && deleting)"
      :title="t('roles.delete')"
      :footer="null"
      :mask-closable="false"
      @cancel="close"
    >
      <form v-if="draft && deleting" class="flex flex-col gap-3" @submit.prevent="submit">
        <Alert type="warning" :message="t('roles.confirm', { code: draft.code })" />
        <ReasonInput v-model="reason" />
        <Alert v-if="save.error.value" type="error" :message="errorText(save.error.value)" />
        <div class="flex gap-2">
          <Button danger html-type="submit" type="primary" :loading="save.isPending.value">{{
            t('roles.delete')
          }}</Button>
          <Button :disabled="save.isPending.value" @click="close">{{ t('common.cancel') }}</Button>
        </div>
      </form>
    </Modal>
  </AdminPage>
</template>
