import { formatInstant, HttpError, isTerminalDenial } from '@stuhelper/client-core'
import { screen, favorite, isFavorite, violations, options } from '../../runtime/page'
import { postPhotos } from '../../runtime/image-canvas'
import { communityCard } from '../../runtime/extensions'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { has } from '../../runtime/routes'
import { editable, myPost, type Post } from './owner'
import { writes } from './fields'

type Comment = Schema['CommunityComment']
const statuses = ['open', 'in_progress', 'completed', 'closed'] as const
const initial = () => ({
  form: { body: '', parent: '', reason: '', category: '' },
  flags: { anonymous: false },
  model: {
    post: null,
    items: [],
    images: {},
    statuses: [],
    categories: [],
    moderated: [],
    moderatedMore: false,
    active: false,
    favorited: false,
    flag: false,
    manageable: false,
    replyPlaceholder: '',
    historyError: false,
    metaError: false,
    imagesError: false,
  },
})
function author(entry: Comment | Post) {
  return entry.anonymous
    ? entry.anonymous_label || t('academic.author.anonymous')
    : entry.author?.display_name || t('academic.author.unavailable')
}
function requestKind(item: Post | Comment) {
  if (item.mine && (item.state === 'hidden' || item.state === 'removed')) return 'appeal'
  if (!item.mine && item.state === 'published') return 'report'
}
function thread(rows: Comment[]) {
  const children = new Map<string, Comment[]>()
  for (const item of rows) if (!item.parent_id) children.set(item.id, [])
  const roots: Comment[] = []
  for (const item of rows) {
    const group = item.parent_id && children.get(item.parent_id)
    if (group) group.push(item)
    else roots.push(item)
  }
  return roots
    .flatMap((r) => [r, ...(children.get(r.id) ?? [])])
    .map((item) => ({
      ...item,
      displayName: author(item),
      date: item.created_at ? formatInstant(item.created_at, ui.loadedLocale) : '',
      author: item.anonymous ? null : item.author,
    }))
}
Page(
  screen(
    'post',
    (v) => {
      const { signal } = v,
        path = { short_code: v.query.code },
        write = writes(v)
      let post: Post | undefined, meta: Schema['CommunityMeta'] | undefined
      let comments: Comment[] = [],
        moderated: Comment[] = []
      let next: string | undefined, historyNext: string | undefined
      let flagged: { kind: 'post' | 'comment'; item: Comment | Post } | undefined
      const active = () => !!post && post.state === 'published' && !post.unavailable_reason
      const writable = () => !!session.principal && !session.principal.closure_effective_at
      const canReply = () => active() && writable() && !post?.locked && !!meta?.posts_enabled
      function target({ id }: Record<string, string> = {}) {
        const item =
          id && comments.find((r) => r.id === id && !r.parent_id && r.state !== 'pending')
        v.fill({ parent: item ? item.id : '' })
        v.set({
          replyPlaceholder: item
            ? t('academic.replies.placeholder', { name: author(item) })
            : t('community.replyPlaceholder'),
        })
      }
      function project() {
        if (!post) return
        const p = post
        v.set({
          post: { ...p, linked_card: communityCard(p), author: p.anonymous ? null : p.author },
          displayName: author(p),
          date: p.created_at ? formatInstant(p.created_at, ui.loadedLocale) : '',
          active: active(),
          manageable: editable(p) && writable() && meta?.posts_enabled === true,
          canReply: canReply(),
          allowAnonymous: !!meta?.allow_anonymous,
          pending: meta?.moderation_mode === 'pending',
          requestKind: requestKind(p) || '',
          channelLabel: t(
            meta?.extension_channels?.find((s) => s.channel === p.channel)?.label_key ||
              'community.' + p.channel,
          ),
          categories: violations(),
          statuses: options('community.', statuses),
          items: thread(comments),
          more: !!next,
          moderated: thread(moderated),
          moderatedMore: !!historyNext,
        })
        if (!v.form.parent || comments.some((row) => row.id === v.form.parent))
          target({ id: v.form.parent })
      }
      async function list(more = false) {
        if (!active() || (more && !next)) return
        const { data } = await api().GET('/api/v1/community/posts/{short_code}/comments', {
          params: { path, query: { cursor: more ? next : undefined, limit: 20 } },
          signal,
        })
        signal.throwIfAborted()
        comments = [...(more ? comments : []), ...data!.items]
        next = data!.next_cursor
        v.set({ items: thread(comments), more: !!next })
        if (v.form.parent && comments.some((row) => row.id === v.form.parent))
          target({ id: v.form.parent })
      }
      async function history(more = false) {
        if (!active() || (more && !historyNext)) return
        try {
          const { data } = await api().GET('/api/v1/me/posts/{short_code}/moderated-comments', {
            params: { path, query: { cursor: more ? historyNext : undefined, limit: 20 } },
            signal,
          })
          signal.throwIfAborted()
          moderated = [
            ...(more ? moderated : []),
            ...(data?.items ?? []).filter(
              (r) => r.mine && (r.state === 'hidden' || r.state === 'removed'),
            ),
          ]
          historyNext = data?.next_cursor
          v.set({ historyError: false })
        } catch (e) {
          if (signal.aborted || (e instanceof HttpError && (e.status === 401 || e.status === 403)))
            throw e
          v.set({ historyError: true })
        }
        v.set({ moderated: thread(moderated), moderatedMore: !!historyNext })
      }
      async function policy() {
        if (!post?.school || (!active() && !editable(post))) return
        const school = post.school
        meta = undefined
        try {
          const { data } = await api().GET('/api/v1/schools/{school}/community/meta', {
            params: { path: { school } },
            signal,
          })
          signal.throwIfAborted()
          meta = data
          v.set({ metaError: false })
        } catch (error) {
          if (signal.aborted || (error instanceof HttpError && [401, 403].includes(error.status)))
            throw error
          v.set({ metaError: true })
        }
        project()
      }
      const photos = postPhotos(v)
      function loadImages() {
        photos.clear()
        if (post && active()) photos.mount([post])
      }
      async function load() {
        post = meta = flagged = undefined
        comments = []
        moderated = []
        next = historyNext = undefined
        photos.clear()
        if (!v.form.body) target()
        v.set({ ...initial().model, more: false })
        const p =
          v.query.mine === '1'
            ? await myPost(path.short_code, signal)
            : (
                await api().GET('/api/v1/community/posts/{short_code}', {
                  params: { path },
                  signal,
                })
              ).data!
        signal.throwIfAborted()
        if (!('body' in p)) return
        post = p
        project()
        await policy()
        if (!active()) return
        await Promise.all([list(), history(), loadFavorite(p.id)])
      }
      async function loadFavorite(id: string) {
        if (!has('favorites')) return
        try {
          v.set({ favorited: await isFavorite(v, 'post', id) })
        } catch (error) {
          if (signal.aborted || isTerminalDenial(error)) throw error
        }
      }
      function rendered() {
        loadImages()
        if (v.query.section === 'comments') {
          v.query.section = ''
          v.set({ focusComments: true }, () =>
            wx.nextTick(() => v.scroll.revealAnchor('comments', -72)),
          )
        }
      }
      async function reload() {
        await load()
        rendered()
      }
      async function refreshComments() {
        if (post) v.set({ 'post.comment_count': post.comment_count })
        if (!v.form.body) target()
        await list()
        await history()
      }
      return {
        load,
        project,
        rendered,
        conflict: reload,
        retryMeta: policy,
        retryImages: loadImages,
        more: () => list(true),
        moreModerated: () => history(true),
        retryModerated: () => history(!!historyNext),
        async setStatus({ status: value }) {
          const status = statuses.find((s) => s === value)
          if (
            !post ||
            !editable(post) ||
            !post.mutual_aid ||
            !meta?.posts_enabled ||
            !writable() ||
            !status ||
            status === post.mutual_aid.status
          )
            return
          const body = { status, expected_revision: post.revision }
          const { data } = await write(['status', path, body], (headers) =>
            api().PATCH('/api/v1/community/posts/{short_code}/mutual-aid-status', {
              signal,
              params: { path, ...headers },
              body,
            }),
          )
          post = { ...post, revision: data!.revision, mutual_aid: { ...post.mutual_aid, status } }
          project()
        },
        async withdraw() {
          if (!post?.mine || !['published', 'pending'].includes(post.state)) return
          const body = { expected_revision: post.revision }
          await write(['withdraw', path, body], (headers) =>
            api().DELETE('/api/v1/community/posts/{short_code}', {
              signal,
              params: { path, ...headers },
              body,
            }),
          )
          v.back()
        },
        async removeComment({ id }) {
          const item = comments.find(
            (r) => r.id === id && r.mine && ['published', 'pending'].includes(r.state),
          )
          if (!item) return
          const body = { expected_revision: item.revision }
          await write(['remove', id, body], (headers) =>
            api().DELETE('/api/v1/community/comments/{id}', {
              signal,
              params: { path: { id }, ...headers },
              body,
            }),
          )
          if (post && item.state === 'published')
            post = { ...post, comment_count: Math.max(0, post.comment_count - 1) }
          await refreshComments()
        },
        target(data) {
          target(data)
          if (v.form.parent) v.scroll.revealAnchor('reply', -72)
        },
        async like() {
          if (!post || !active() || !writable()) return
          const liked = post.liked
          await write(['like', path, liked], (headers) => {
            const params = { path, ...headers }
            return liked
              ? api().DELETE('/api/v1/community/posts/{short_code}/like', { params, signal })
              : api().PUT('/api/v1/community/posts/{short_code}/like', { params, signal })
          })
          post = {
            ...post,
            liked: !liked,
            like_count: Math.max(0, post.like_count + (liked ? -1 : 1)),
          }
          project()
        },
        async favorite() {
          if (!post || !active() || !writable() || !has('favorites')) return
          if (await favorite(v, 'post', post.id)) v.set({ favorited: true })
        },
        async reply() {
          if (!post || !canReply()) return
          const text = v.form.body.trim(),
            parent_id = v.form.parent || undefined,
            anonymous = !!v.flags.anonymous
          if (
            !text ||
            [...text].length > 4000 ||
            (anonymous && !meta?.allow_anonymous) ||
            (parent_id &&
              !comments.some((r) => r.id === parent_id && r.state === 'published' && !r.parent_id))
          )
            return v.done('error.invalid')
          const body = { body: text, parent_id, anonymous }
          const { data } = await write(['reply', path, body], (headers) =>
            api().POST('/api/v1/community/posts/{short_code}/comments', {
              signal,
              params: { path, ...headers },
              body,
            }),
          )
          v.fill({ body: '' }, { anonymous: false })
          if (data!.state === 'published') post = { ...post, comment_count: post.comment_count + 1 }
          v.done('resources.' + data!.state)
          await refreshComments()
        },
        flag({ id }) {
          const item = id ? [...comments, ...moderated].find((c) => c.id === id) : post
          if (!item || !requestKind(item) || !writable()) return
          flagged = { kind: id ? 'comment' : 'post', item }
          v.fill({ reason: '', category: '' })
          v.set({ flag: true, appealing: requestKind(item) === 'appeal' }, () =>
            v.scroll.revealAnchor('request', -72),
          )
        },
        cancel() {
          flagged = undefined
          v.set({ flag: false })
          v.fill({ reason: '', category: '' })
        },
        async report() {
          if (!flagged || !writable()) return
          const kind = requestKind(flagged.item),
            reason = v.form.reason.trim()
          const category =
            kind === 'report'
              ? violations().find((c) => c.value === v.form.category)?.value
              : undefined
          if (!kind || !reason || [...reason].length > 500 || (kind === 'report' && !category))
            return v.done('error.invalid')
          const body: Schema['CommunityRequest'] = { kind, category, reason }
          if (flagged.kind === 'comment') {
            const id = flagged.item.id
            await write(['request', id, body], (headers) =>
              api().POST('/api/v1/community/comments/{id}/requests', {
                signal,
                params: { path: { id }, ...headers },
                body,
              }),
            )
          } else
            await write(['request', path, body], (headers) =>
              api().POST('/api/v1/community/posts/{short_code}/requests', {
                signal,
                params: { path, ...headers },
                body,
              }),
            )
          flagged = undefined
          v.set({ flag: false })
          v.fill({ reason: '', category: '' })
          v.done('resources.sent')
        },
      }
    },
    { initial, incremental: true, diffItems: true },
  ),
)
