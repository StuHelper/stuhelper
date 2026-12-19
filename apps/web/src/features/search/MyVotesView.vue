<script setup lang="ts">
import { ThumbsDown, ThumbsUp } from 'lucide-vue-next'
import { errorCode } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import VoteWithdrawal from './VoteWithdrawal.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import MeLayout from '../account/MeLayout.vue'
import { useMyVotes } from '../academic/api'
const { t } = useI18n()
const list = useMyVotes()
</script>

<template>
  <MeLayout :title="t('search.votes.title')" :description="t('search.votes.description')">
    <PagedState
      :status="list.isError.value ? 'error' : list.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(list.error.value)"
      :count="list.data.value?.length ?? 0"
      next=""
      :appending="false"
      :empty-text="t('search.votes.empty')"
      @retry="list.refetch()"
    >
      <ul class="group">
        <li v-for="vote in list.data.value" :key="vote.short_code">
          <RouterLink class="group-row has-icon" :to="`/reviews/${encodeURIComponent(vote.short_code)}`">
            <span class="icon-tile">
              <component :is="vote.vote === 1 ? ThumbsUp : ThumbsDown" aria-hidden="true" />
            </span>
            <span class="group-body">
              <span class="group-title">
                {{ t('search.votes.review') }}
                <bdi>#{{ vote.short_code }}</bdi>
              </span>
              <span class="subtle">
                {{ t(vote.vote === 1 ? 'search.votes.up' : 'search.votes.down') }}
              </span>
            </span>
          </RouterLink>
          <VoteWithdrawal :id="vote.short_code" />
        </li>
      </ul>
    </PagedState>
  </MeLayout>
</template>
