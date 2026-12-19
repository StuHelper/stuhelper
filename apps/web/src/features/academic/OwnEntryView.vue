<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter, useRoute } from 'vue-router'
import { errorCode } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import BackLink from '../../shared/ui/BackLink.vue'
import MeLayout from '../account/MeLayout.vue'
import { useMyReview } from './api'
import ReviewCard from './ReviewCard.vue'

// One of the author's own entries, including entries that are not public.
const route = useRoute()
const { t } = useI18n()
const router = useRouter()
const entry = useMyReview(() => String(route.params.id))
</script>

<template>
  <MeLayout :title="t('me.ownEntry')">
    <div class="stack">
      <p>
        <BackLink v-slot="{ parent }" to="/me/reviews">
          {{ parent ? t('me.backToReviews') : t('common.back') }}
        </BackLink>
      </p>
      <AsyncState
        :status="entry.isError.value ? 'error' : entry.isPending.value ? 'loading' : 'ready'"
        :error="errorCode(entry.error.value)"
        @retry="entry.refetch()"
      >
        <ReviewCard
          v-if="entry.data.value"
          :review="entry.data.value"
          appendable
          compact
          @removed="router.replace('/me/reviews')"
        />
      </AsyncState>
    </div>
  </MeLayout>
</template>
