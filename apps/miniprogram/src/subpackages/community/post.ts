import { screen, pagination, favorite, violations, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { myPost } from './owner'
import type { Schema } from '../../runtime/session'
Page(
  screen('post', (v) => {
    const path = { short_code: v.query.code }
    let post: Extract<Schema['CommunityPost'], { title: string }>
    let comment = ''
    const list = pagination(
      v,
      async (cursor) =>
        (
          await api().GET('/api/v1/community/posts/{short_code}/comments', {
            params: { path, query: { cursor } },
          })
        ).data!,
    )
    async function load() {
      const p =
        v.query.mine === '1'
          ? await myPost(path.short_code, v.signal)
          : (await api().GET('/api/v1/community/posts/{short_code}', { params: { path } })).data!
      if (!('body' in p)) return v.set({ post: null })
      post = p
      const manageable = p.mine && (p.state === 'published' || p.state === 'pending')
      v.set({
        post,
        categories: violations(),
        manageable,
        active: p.state === 'published',
        statuses: options('community.', ['open', 'in_progress', 'completed', 'closed']),
      })
      if (p.state !== 'published') return
      await list()
      const images: string[] = []
      for (const image of p.images) {
        v.signal.throwIfAborted()
        const file = await v.files.open(
          '/api/v1/community/posts/' + path.short_code + '/images/' + image.media_asset_id,
          image.mime_type,
          image.size_bytes,
          { inline: true },
        )
        if (file.image) images.push(file.image)
      }
      v.set({ images })
    }
    return {
      load,
      more: () => list(true),
      conflict: load,
      async setStatus({ status }) {
        if (
          status !== 'open' &&
          status !== 'closed' &&
          status !== 'completed' &&
          status !== 'in_progress'
        )
          return
        const result = await api().PATCH('/api/v1/community/posts/{short_code}/mutual-aid-status', {
          params: { path, ...mutation() },
          body: { status, expected_revision: post.revision },
        })
        post = {
          ...post,
          revision: result.data!.revision,
          mutual_aid: { ...post.mutual_aid, status },
        }
        v.set({ post })
      },
      async withdraw() {
        await api().DELETE('/api/v1/community/posts/{short_code}', {
          params: { path, ...mutation() },
          body: { expected_revision: post.revision },
        })
        v.back()
      },
      async removeComment({ id, revision }) {
        await api().DELETE('/api/v1/community/comments/{id}', {
          params: { path: { id }, ...mutation() },
          body: { expected_revision: Number(revision) },
        })
        await list()
      },
      target({ id }) {
        v.fill({ parent: id || '' })
      },
      async like() {
        const params = { path, ...mutation() }
        if (post.liked) await api().DELETE('/api/v1/community/posts/{short_code}/like', { params })
        else await api().PUT('/api/v1/community/posts/{short_code}/like', { params })
        post = { ...post, liked: !post.liked, like_count: post.like_count + (post.liked ? -1 : 1) }
        v.set({ post })
      },
      async favorite() {
        await favorite('post', post.id)
        v.done('favorites.saved')
      },
      async reply() {
        await api().POST('/api/v1/community/posts/{short_code}/comments', {
          params: { path, ...mutation() },
          body: {
            body: v.form.body,
            parent_id: v.form.parent || undefined,
            anonymous: v.flags.anonymous,
          },
        })
        v.fill({ body: '', parent: '' })
        await list()
      },
      flag({ id }) {
        comment = id || ''
        v.set({ flag: true })
      },
      async report() {
        const body = { reason: v.form.reason, category: v.form.category, kind: 'report' as const }
        if (comment)
          await api().POST('/api/v1/community/comments/{id}/requests', {
            params: { path: { id: comment }, ...mutation() },
            body,
          })
        else
          await api().POST('/api/v1/community/posts/{short_code}/requests', {
            params: { path, ...mutation() },
            body,
          })
        v.set({ flag: false })
        v.done('academic.review.reportSent')
      },
    }
  }),
)
