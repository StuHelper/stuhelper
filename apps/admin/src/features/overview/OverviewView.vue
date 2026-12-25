<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Card, Col, Row, Statistic, Table, Tag } from 'ant-design-vue'
import { errorCode, useFormat, useSchoolScope, useScopedQuery } from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'

const { t, te } = useI18n()
const format = useFormat()
const school = useSchoolScope()

const query = useScopedQuery(
  'admin-overview',
  async (api) =>
    (
      await api().GET('/api/v1/admin/overview', {
        params: { query: { school: school.value || undefined } },
      })
    ).data!,
  () => school.value,
)

const capColumns = computed(() => [
  { key: 'capability', title: t('overview.capability') },
  { key: 'enabled', title: t('page.common.status') },
])

const capabilityRows = computed(() =>
  (query.data.value?.capabilities ?? []).map((capability) => ({ capability, enabled: true })),
)

function cardTitle(key: string) {
  const i18nKey = 'overview.cards.' + key
  return te(i18nKey) ? t(i18nKey) : key
}
</script>

<template>
  <AdminPage :title="t('overview.title')" :description="t('overview.description')">
    <LoadState
      :status="query.error.value ? 'error' : query.data.value ? 'ready' : 'loading'"
      :error="query.error.value ? errorCode(query.error.value) : ''"
      @retry="query.refetch()"
    >
      <div v-if="query.data.value" class="flex flex-col gap-4">
        <Alert
          v-if="query.data.value.oldest_pending_at"
          type="warning"
          show-icon
          :message="
            t('overview.oldestPending', {
              time: format.dateTime(query.data.value.oldest_pending_at),
            })
          "
        />

        <Row :gutter="[16, 16]">
          <Col
            v-for="card in query.data.value.cards"
            :key="card.key"
            :xs="24"
            :sm="12"
            :lg="8"
            :xl="6"
          >
            <RouterLink :to="card.route_path" class="block">
              <Card hoverable size="small" :data-testid="'overview-card-' + card.key">
                <Statistic
                  :title="cardTitle(card.key)"
                  :value="card.count"
                  :value-style="card.danger && card.count > 0 ? { color: '#cf1322' } : undefined"
                />
              </Card>
            </RouterLink>
          </Col>
        </Row>

        <Card :title="t('overview.healthTitle')" size="small">
          <Table
            :columns="capColumns"
            :data-source="capabilityRows"
            row-key="capability"
            :pagination="false"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'capability'">
                <code>{{ record.capability }}</code>
                <span v-if="te('capability.' + record.capability)" class="ms-2 text-muted-foreground">
                  {{ t('capability.' + record.capability) }}
                </span>
              </template>
              <Tag v-else-if="column.key === 'enabled'" :color="record.enabled ? 'green' : 'default'">
                {{ t(record.enabled ? 'overview.enabled' : 'overview.disabled') }}
              </Tag>
            </template>
          </Table>
        </Card>
      </div>
    </LoadState>
  </AdminPage>
</template>
