import { screen, favorite, options } from '../runtime/page'
import { postPhotos } from '../runtime/image-canvas'
import { note, toggleLike } from './notes'
import { api } from '../runtime/http'
import { publishSession, session, type Schema } from '../runtime/session'
import { has, slotEntries } from '../runtime/routes'
import { t } from '../runtime/i18n'
import { isTerminalDenial } from '@stuhelper/client-core'
import { avatarTone, columns } from '../runtime/gradients'
import { channels, targetPicker, zones } from './feed.targets'

type Post = Schema['CommunityPost']
type Group = Schema['Group']

const initial = () => ({
  form: {
    section: '',
    channel: 'all',
    mineChannel: 'all',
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
        ...(has('community') ? [{ value: 'posts', name: t('mobile.discoverPosts') }] : []),
        ...(has('groups') || slotEntries('groups.directory').length
          ? [{ value: 'groups', name: t('groups.title') }]
          : []),
      ]
      const saved = new Set<string>()
      let specs: Schema['CommunityChannelSpec'][] = []
      let items: (Post | Group)[] = [],
        next: string | undefined,
        queryText = ''
      let draft: Record<string, string> | undefined
      async function changed() {
        if (draft) return project()
        await list()
      }
      const picker = targetPicker(
        v,
        () => specs,
        changed,
      )
      const campuses = session.schools.find((s) => s.slug === v.school)?.campuses ?? []
      function project() {
        const all = { value: '', label: t('common.all') }
        const choices = channels(specs, v.form.zone)
        const projected = items.map((item) => 'body' in item ? {
          ...note(item),
          favorited: saved.has(item.id),
          campusName: campuses.find((c) => c.slug === item.campus)?.name,
        } : { ...item, avatar: avatarTone(item.id), height: 0 })
        v.set({
          sections: sections(),
          filterCount: v.form.channel === 'mine' ? 1 + Number(!!v.form.zone) + Number(v.form.mineChannel !== 'all') :
            [v.form.campus, v.form.zone, v.form.linkedKind].filter(Boolean).length,
          directory: slotEntries('groups.directory'),
          extra: slotEntries('square.sections'),
          zones: [all, ...options('community.', zones)],
          campuses: [all, ...campuses.map((c) => ({ value: c.slug, label: c.name }))],
          channels: [
            { value: 'all', label: all.label },
            ...choices,
          ],
          channelLabels: Object.fromEntries(choices.map((c) => [c.value, c.label])),
          items: projected,
          columns: columns(projected),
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
      const photos = postPhotos(v, true)
      let rendered = false
      function mount(rows: (Post | Group)[]) {
        photos.mount(rows.filter((row): row is Extract<Post, { body: string }> => 'body' in row))
      }
      async function list(more = false) {
        const { section, channel, linkedKind, linkedId, campus } = v.form
        if (!more) {
          saved.clear()
          photos.clear()
          items = []
          next = undefined
          queryText = [...v.form.q.trim()].slice(0, 128).join('')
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
              ? (await api().GET('/api/v1/me/posts', {
                  params: { query: {
                    ...query,
                    zone: zones.find((z) => z === v.form.zone),
                    channel: channels(specs, v.form.zone).find((c) => c.value === v.form.mineChannel)?.value,
                  } },
                  signal,
                })).data!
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
        const visible = section === 'posts' && channel === 'mine'
          ? page.items.filter((item) => 'mine' in item && item.mine)
          : page.items
        const rows = visible.map((item) =>
          'body' in item ? { ...item, body: item.body.slice(0, 320) } : item,
        )
        const ids = rows.filter((row) => 'body' in row && row.state === 'published' &&
          !row.unavailable_reason).map((row) => row.id)
        if (ids.length && has('favorites')) {
          try {
            const { data } = await api().GET('/api/v1/favorites/items', {
              params: { query: { kind: 'post', target_ids: ids.join(','), limit: 100 } },
              signal,
            })
            signal.throwIfAborted()
            for (const row of data!.items) saved.add(row.target_id)
          } catch (error) {
            if (signal.aborted || isTerminalDenial(error))
              throw error
          }
        }
        items = [...items, ...rows]
        next = page.next_cursor
        project()
        if (rendered) mount(rows)
      }
      function discardFilters() {
        if (!draft) return
        picker.reset()
        v.fill(draft)
        draft = undefined
        project()
      }
      async function load() {
        v.drawer(false)
        rendered = false
        const section =
          sections().find((s) => s.value === (v.query.section || v.form.section))?.value ??
          sections()[0]?.value ??
          ''
        v.fill({ section })
        project()
        if (section === 'posts' && session.principal && v.school && has('community')) await metadata()
        const preset = v.query.mine === '1' ? 'mine' : v.query.channel
        if (preset) {
          picker.reset()
          v.fill({ campus: '', zone: '', q: '', mineChannel: 'all' })
        }
        const channel = preset || v.form.channel
        v.fill({
          section,
          channel:
            channel === 'mine' || channels(specs, v.form.zone).some((c) => c.value === channel)
              ? channel
              : 'all',
        })
        if (v.school) v.query.mine = v.query.channel = v.query.section = ''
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
        rendered() {
          rendered = true
          mount(items)
        },
        project,
        ...picker.actions,
        more: () => draft ? undefined : list(true),
        filters() {
          draft ??= { ...v.form }
          v.drawer(true, discardFilters)
        },
        closeFilters() {
          v.drawer(false)
        },
        applyFilters() {
          if (!draft) return
          draft = undefined
          v.drawer(false)
          return list()
        },
        browse: () => list(),
        async filter({ section, channel }) {
          v.fill({ section: section || v.form.section, channel: channel || v.form.channel })
          if (section === 'posts' && session.principal && v.school && has('community')) await metadata()
          if (channel === 'mine') {
            picker.reset()
            v.fill({ zone: '', campus: '' })
          }
          return changed()
        },
        mineChannel({ value }) {
          if (v.form.channel !== 'mine') return
          v.fill({ mineChannel: value })
          return changed()
        },
        zone({ value }) {
          v.fill({ zone: value, channel: v.form.channel === 'mine' ? 'mine' : 'all', mineChannel: 'all' })
          if (!picker.allowed(v.form.linkedKind)) picker.reset()
          return changed()
        },
        campus({ value }) {
          v.fill({ campus: value })
          return changed()
        },
        clear() {
          picker.reset()
          v.fill({ zone: '', campus: '', channel: 'all', q: '' })
          return changed()
        },
        retryCover: photos.retry,
        async like({ id }) {
          const post = interactive(id)
          if (!post) return
          await toggleLike(post, signal)
          project()
        },
        async favorite({ id }) {
          if (!interactive(id) || !has('favorites')) return
          await favorite(v, 'post', id)
          signal.throwIfAborted()
          saved.add(id)
          project()
        },
      }
    },
    { initial, diffItems: true },
  ),
)
