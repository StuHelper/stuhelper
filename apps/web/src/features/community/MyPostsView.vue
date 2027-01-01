<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useScopedPages, errorCode } from '@stuhelper/vue-core'
import MeLayout from '../account/MeLayout.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { useToast } from '../../shared/ui/toast'
import type { Schema } from '../../shared/school'
import Composer from './Composer.vue'
import EntryActions from './EntryActions.vue'
import { isStub, postPath, type Post, type Receipt } from './api'
import './community.css'
const { t } = useI18n()
const toast = useToast()
const editing = ref<Post>()
const { data, error, isPending, refetch, isFetchNextPageError, isFetchingNextPage, fetchNextPage } = useScopedPages<
  Schema['CommunityPageCommunityPost']
>({
  name: 'my-posts',
  args: () => null,
  load: async (api, cursor) =>
    (await api().GET('/api/v1/me/posts', { params: { query: { cursor } } })).data!,
})
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
function saved(result: Receipt) {
  editing.value = undefined
  toast(t('resources.' + result.state))
  void refetch()
}
</script>
<template>
  <MeLayout :title="t('community.mine')">
    <div class="community appear">
      <PagedState
        :status="error ? 'error' : isPending ? 'loading' : 'ready'"
        :error="errorCode(error)"
        :count="rows.length"
        :next="data?.pages.at(-1)?.next_cursor ?? ''"
        :appending="isFetchingNextPage"
        :append-error="isFetchNextPageError"
        @more="fetchNextPage()"
        @retry="refetch()"
      >
        <article v-for="p in rows" :key="p.id" class="card stack">
          <p v-if="isStub(p)">{{ t('community.unavailable') }}</p>
          <template v-else>
            <RouterLink
              v-if="p.state === 'published'"
              class="card-title"
              :to="postPath(p.short_code)"
              >{{ p.title }}</RouterLink
            >
            <h2 v-else>{{ p.title }}</h2>
            <div class="tools">
              <StatusTag :tone="p.state === 'published' ? 'success' : 'warning'">{{
                t('resources.' + p.state)
              }}</StatusTag>
              <StatusTag v-if="p.unavailable_reason" tone="warning">{{
                t('community.unavailable')
              }}</StatusTag>
              <button
                v-if="!p.locked && ['pending', 'published'].includes(p.state)"
                class="btn btn-sm"
                @click="editing = p"
              >
                {{ t('community.edit') }}
              </button>
              <EntryActions :entry="p" @withdrawn="refetch()" />
            </div>
          </template>
        </article>
      </PagedState>
      <Composer
        v-if="editing"
        :school="editing.school"
        :post="editing"
        @close="editing = undefined"
        @saved="saved"
      />
    </div>
  </MeLayout>
</template>
