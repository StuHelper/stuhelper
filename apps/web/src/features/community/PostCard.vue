<script setup lang="ts">
import QuickModeration from '../moderation/QuickModeration.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Heart, MessageCircle, Link2 } from 'lucide-vue-next'
import { useFormat, useRuntime, useScopedMutation, useErrorText } from '@stuhelper/vue-core'
import StatusTag from '../../shared/ui/StatusTag.vue'
import FavoriteButton from '../favorites/FavoriteButton.vue'
import CommunityImage from './CommunityImage.vue'
import { postPath, type Post } from './api'
const props = defineProps<{ post: Post; detail?: boolean; channelLabel?: string }>()
const emit = defineEmits<{ changed: [] }>()
const { t, te } = useI18n()
const format = useFormat()
const { extensions } = useRuntime()
const customLinkRenderer = computed(() => {
  const kind = props.post.linked_card?.kind
  if (!kind) return undefined
  for (const ext of extensions) {
    const renderer = ext.communityLinkRenderers?.[kind]
    if (renderer) return renderer
  }
  return undefined
})
const linked = computed(() => {
  const p = props.post
  if (!p.linked_short_code) return
  return (
    (p.linked_kind === 'course'
      ? '/courses/'
      : p.linked_kind === 'teacher'
        ? '/teachers/'
        : '/resources/') + p.linked_short_code
  )
})
const like = useScopedMutation<{ short_code: string; liked: boolean }>(
  async (http, { short_code, liked }, key) => {
    const params = { path: { short_code }, header: { 'Idempotency-Key': key } }
    if (liked) await http.api().DELETE('/api/v1/community/posts/{short_code}/like', { params })
    else await http.api().PUT('/api/v1/community/posts/{short_code}/like', { params })
  },
)
const errorText = useErrorText()
</script>
<template>
  <article class="card stack community-post-card">
    <div class="tools">
      <StatusTag v-if="post.pinned">{{ t('community.pinned') }}</StatusTag><StatusTag
        v-if="post.locked"
        >{{ t('community.locked') }}</StatusTag
      >
      <StatusTag>{{ t('community.' + post.zone) }}</StatusTag>
      <span class="muted">{{ t(channelLabel || (te('community.channels.' + post.channel) ? 'community.channels.' + post.channel : 'community.' + post.channel)) }}</span>
      <QuickModeration module="community" :target="post" />
    </div>
    <RouterLink v-if="!detail" class="card-title" :to="postPath(post.short_code)">{{
      post.title
    }}</RouterLink>
    <small class="muted"
      ><bdi>{{
        post.anonymous
          ? t('academic.author.anonymous') + ' · ' + post.anonymous_label
          : post.author?.display_name || t('common.unknown')
      }}</bdi>
      · {{ format.dateTime(post.created_at) }}</small
    >
    <p class="body" :class="{ excerpt: !detail }" dir="auto">{{ post.body }}</p>
    <div v-if="post.mutual_aid" class="tools aid">
      <strong>{{ t('community.' + post.mutual_aid.status) }}</strong>
      <span v-if="post.mutual_aid.location">{{ post.mutual_aid.location }}</span>
      <span v-if="post.mutual_aid.time_hint">{{ post.mutual_aid.time_hint }}</span>
      <span v-if="detail && post.mutual_aid.contact_hint"
        >{{ t('community.contact') }} · {{ post.mutual_aid.contact_hint }}</span
      >
      <slot name="status" />
    </div>
    <div v-if="post.images.length" class="gallery">
      <CommunityImage
        v-for="(i, index) in detail ? post.images : post.images.slice(0, 3)"
        :key="i.media_asset_id"
        :code="post.short_code"
        :asset="i.media_asset_id"
        :lazy="!detail"
        :overflow="!detail && index === 2 ? post.images.length - 3 : 0"
      />
    </div>
    <component
      v-if="post.linked_card && customLinkRenderer && !post.unavailable_reason"
      :is="customLinkRenderer"
      :card="post.linked_card"
      :school="post.school"
    />
    <RouterLink
      v-else-if="post.linked_card && post.linked_card.route_hint && !post.unavailable_reason"
      class="tools"
      :to="post.linked_card.route_hint"
    >
      <Link2 :size="16" />{{ post.linked_card.title }}
      <span v-if="post.linked_card.subtitle" class="subtle"> · {{ post.linked_card.subtitle }}</span>
    </RouterLink>
    <RouterLink v-else-if="linked && !post.unavailable_reason" class="tools" :to="linked"
      ><Link2 :size="16" />{{ t('search.kinds.' + post.linked_kind) }} ·
      {{ post.linked_title || post.linked_short_code }}</RouterLink
    >
    <div v-if="post.tags.length" class="tools">
      <span v-for="v in post.tags" :key="v" class="tag">#{{ v }}</span>
    </div>
    <footer class="tools card-foot">
      <button
        class="btn btn-sm"
        :aria-label="t('community.like')"
        :aria-pressed="post.liked"
        :disabled="like.isPending.value || !!post.unavailable_reason"
        @click="
          like.mutate(
            { short_code: post.short_code, liked: post.liked },
            { onSuccess: () => emit('changed') },
          )
        "
      >
        <Heart :fill="post.liked ? 'currentColor' : 'none'" />{{ format.number(post.like_count) }}
      </button>
      <FavoriteButton v-if="!post.unavailable_reason" kind="post" :id="post.id" />
      <RouterLink
        v-if="!post.unavailable_reason"
        class="btn btn-sm"
        :to="postPath(post.short_code) + '#comments'"
        ><MessageCircle />{{ format.number(post.comment_count) }}</RouterLink
      >
      <slot />
    </footer>
    <small v-if="like.error.value" role="alert">{{ errorText(like.error.value) }}</small>
  </article>
</template>
