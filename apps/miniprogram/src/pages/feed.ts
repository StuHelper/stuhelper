import { screen, favorite, options } from '../runtime/page'
import { communityCard } from '../runtime/extensions'
import { api, mutation } from '../runtime/http'
import { publishSession, session, type Schema } from '../runtime/session'
import { has, slotEntries } from '../runtime/routes'
import { t, ui } from '../runtime/i18n'
import { formatInstant } from '@stuhelper/client-core'
import { channels, targetPicker, zones } from './feed.targets'

type Post = Schema['CommunityPost']
type Group = Schema['Group']

const initial = () => ({
  form: {
    section: '',
    channel: 'all',
    q: '',
    campus: '',
    zone: '',
    linkedKind: '',
    linkedId: '',
    targetName: '',
    targetQuery: '',
  },
  model: {
    sections: [],
    channels: [],
    directory: [],
    extra: [],
    channelLabels: {},
    items: [],
    images: {},
    more: false,
  },
})

Page(
  screen(
    'feed',
    (v) => {
      const { signal } = v
      const path = { school: v.school }
      const sections = () => [
        ...(has('community') ? [{ value: 'posts', name: t('search.kinds.post') }] : []),
        ...(has('groups') || slotEntries('groups.directory').length
          ? [{ value: 'groups', name: t('groups.title') }]
          : []),
      ]
      let specs: Schema['CommunityChannelSpec'][] = []
      let items: (Post | Group)[] = [],
        next: string | undefined,
        queryText = ''
      const picker = targetPicker(
        v,
        () => specs,
        () => list(),
      )
      const campuses = session.schools.find((s) => s.slug === v.school)?.campuses ?? []
      function project() {
        const all = { value: '', label: t('common.all') }
        const choices = channels(specs, v.form.zone)
        v.set({
          sections: sections(),
          directory: slotEntries('groups.directory'),
          extra: slotEntries('square.sections'),
          zones: [all, ...options('community.', zones)],
          campuses: [all, ...campuses.map((c) => ({ value: c.slug, label: c.name }))],
          channels: [
            { value: 'all', label: all.label },
            { value: 'mine', label: t('community.mine') },
            ...choices,
          ],
          channelLabels: Object.fromEntries(choices.map((c) => [c.value, c.label])),
          items: items.map((item) =>
            'body' in item
              ? {
                  ...item,
                  linked_card: communityCard(item),
                  author: item.anonymous ? null : item.author,
                  date: item.created_at ? formatInstant(item.created_at, ui.loadedLocale) : '',
                }
              : item,
          ),
          more: !!next,
        })
        picker.project()
      }
      async function metadata() {
        const { data } = await api().GET('/api/v1/schools/{school}/community/meta', {
          params: { path },
          signal,
        })
        signal.throwIfAborted()
        if (v.school === session.school) {
          session.postsEnabled = data!.posts_enabled
          publishSession()
        }
        specs = data!.extension_channels
        v.set({ postsEnabled: data!.posts_enabled })
      }
      const images: Record<string, string[]> = {}
      let batch = 0
      function loadPhotos(posts: (Post | Group)[]) {
        const current = batch
        void previews(posts, current).catch((error) => {
          if (!signal.aborted && current === batch) console.warn('Post preview failed', error)
        })
      }
      async function previews(posts: (Post | Group)[], current: number) {
        for (const post of posts) {
          signal.throwIfAborted()
          if (current !== batch) return
          if (
            !('images' in post) ||
            post.state !== 'published' ||
            post.unavailable_reason ||
            !post.images.length
          )
            continue
          const files: string[] = []
          for (const image of post.images.slice(0, 3)) {
            const { image: src } = await v.files.open(
              '/api/v1/community/posts/' + post.short_code + '/images/' + image.media_asset_id,
              image.mime_type,
              image.size_bytes,
              { inline: true },
            )
            signal.throwIfAborted()
            if (current !== batch) return
            files.push(src!)
          }
          images[post.id] = files
          v.set({ images })
        }
      }
      async function list(more = false) {
        const { section, channel, linkedKind, linkedId, campus } = v.form
        if (!more) {
          batch++
          items = []
          next = undefined
          queryText = v.form.q.trim()
          v.files.clear()
          for (const key of Object.keys(images)) delete images[key]
          v.set({ images })
          project()
        }
        if (
          !session.principal ||
          !v.school ||
          !section ||
          (more && !next) ||
          (section === 'groups' ? !has('groups') : !has('community'))
        )
          return
        const query = { cursor: more ? next : undefined, q: queryText || undefined }
        const linked_kind = picker.allowed(linkedKind) ? linkedKind : undefined
        const page =
          section === 'groups'
            ? (
                await api().GET('/api/v1/schools/{school}/groups', {
                  params: { path, query },
                  signal,
                })
              ).data!
            : channel === 'mine'
              ? (await api().GET('/api/v1/me/posts', { params: { query }, signal })).data!
              : (
                  await api().GET('/api/v1/schools/{school}/community/posts', {
                    params: {
                      path,
                      query: {
                        ...query,
                        zone: zones.find((z) => z === v.form.zone),
                        campus: campus || undefined,
                        channel: channels(specs, v.form.zone).find((c) => c.value === channel)
                          ?.value,
                        linked_kind,
                        linked_id: linked_kind && linkedId ? linkedId : undefined,
                      },
                    },
                    signal,
                  })
                ).data!
        signal.throwIfAborted()
        const rows = page.items.map((item) =>
          'body' in item ? { ...item, body: item.body.slice(0, 320) } : item,
        )
        items = [...items, ...rows]
        next = page.next_cursor
        project()
        loadPhotos(rows)
      }
      async function load() {
        const section =
          sections().find((s) => s.value === (v.query.section || v.form.section))?.value ??
          sections()[0]?.value ??
          ''
        if (session.principal && v.school && has('community')) await metadata()
        const preset = v.query.mine === '1' ? 'mine' : v.query.channel
        if (preset) {
          picker.reset()
          v.fill({ campus: '', zone: '', q: '' })
        }
        const channel = preset || v.form.channel
        v.fill({
          section,
          channel:
            channel === 'mine' || channels(specs, v.form.zone).some((c) => c.value === channel)
              ? channel
              : 'all',
        })
        v.query.mine = v.query.channel = v.query.section = ''
        await list()
      }
      function interactive(id: string) {
        if (!session.principal || session.principal.closure_effective_at || !has('community'))
          return
        return items.find(
          (p): p is Extract<Post, { body: string }> =>
            'body' in p && p.id === id && p.state === 'published' && !p.unavailable_reason,
        )
      }
      return {
        load,
        project,
        ...picker.actions,
        more: () => list(true),
        filter({ section, channel }) {
          v.fill({ section: section || v.form.section, channel: channel || v.form.channel })
          if (channel === 'mine') {
            picker.reset()
            v.fill({ zone: '', campus: '' })
          }
          return list()
        },
        zone({ value }) {
          v.fill({ zone: value, channel: 'all' })
          if (!picker.allowed(v.form.linkedKind)) picker.reset()
          return list()
        },
        campus({ value }) {
          v.fill({ campus: value })
          return list()
        },
        clear() {
          picker.reset()
          v.fill({ zone: '', campus: '', channel: 'all', q: '' })
          return list()
        },
        async like({ id }) {
          const post = interactive(id)
          if (!post) return
          const params = { path: { short_code: post.short_code }, ...mutation() }
          if (post.liked)
            await api().DELETE('/api/v1/community/posts/{short_code}/like', { params, signal })
          else await api().PUT('/api/v1/community/posts/{short_code}/like', { params, signal })
          signal.throwIfAborted()
          post.like_count = Math.max(0, post.like_count + (post.liked ? -1 : 1))
          post.liked = !post.liked
          project()
        },
        async favorite({ id }) {
          if (!interactive(id) || !has('favorites')) return
          await favorite(v, 'post', id)
        },
      }
    },
    { initial },
  ),
)
