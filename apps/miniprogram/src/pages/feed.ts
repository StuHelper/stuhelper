import { screen, options } from '../runtime/page'
import { api } from '../runtime/http'
import { publishSession, session, type Schema } from '../runtime/session'
import { has, slotEntries } from '../runtime/routes'
import { t } from '../runtime/i18n'

type Post = Schema['CommunityPost']
type Group = Schema['Group']
type Stream = { rows: (Post | Group)[]; next?: string; loaded: boolean }
const initial = () => ({
  form: { section: '', channel: 'all', q: '' },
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
  screen('feed', (v) => {
    const { signal } = v
    const directory = slotEntries('groups.directory')
    const sections = [
      ...(has('community') ? [{ value: 'posts', name: t('search.kinds.post') }] : []),
      ...(has('groups') || directory.length ? [{ value: 'groups', name: t('groups.title') }] : []),
    ]
    const path = { school: v.school }
    const channels = [
      { value: 'all', label: t('common.all') },
      ...options('community.', [
        'campus',
        'mutual_aid',
        'mine',
        'market',
        'team',
        'errand',
        'agency',
      ]),
    ]
    async function metadata() {
      const { data } = await api().GET('/api/v1/schools/{school}/community/meta', {
        params: { path },
        signal,
      })
      signal.throwIfAborted()
      session.postsEnabled = data!.posts_enabled
      publishSession()
      for (const spec of data!.extension_channels) {
        if (!channels.some((c) => c.value === spec.channel))
          channels.push({ value: spec.channel, label: t(spec.label_key) })
      }
      v.set({
        channels,
        channelLabels: Object.fromEntries(channels.map((c) => [c.value, c.label])),
      })
    }
    const stream = (): Stream => {
      const key = v.form.section + ':' + v.form.channel
      if (!v.memory.has(key)) v.memory.set(key, { rows: [], loaded: false })
      return v.memory.get(key) as Stream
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
        if (!('images' in post) || post.state !== 'published' || !post.images.length) continue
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
      const { section, channel, q } = v.form
      if (!section || !session.principal || !v.school || (section === 'groups' && !has('groups')))
        return
      const state = stream()
      if (!more) {
        batch++
        v.files.clear()
        for (const key of Object.keys(images)) delete images[key]
        v.set({ images })
      }
      const query = { cursor: more ? state.next : undefined, q: q || undefined }
      const params = { path, query }
      const page =
        section === 'groups'
          ? (await api().GET('/api/v1/schools/{school}/groups', { params, signal })).data!
          : channel === 'mine'
            ? (await api().GET('/api/v1/me/posts', { params: { query }, signal })).data!
            : (
                await api().GET('/api/v1/schools/{school}/community/posts', {
                  params: {
                    path,
                    query: {
                      ...query,
                      zone: channel === 'mutual_aid' ? 'mutual_aid' : undefined,
                      channel: channel === 'all' || channel === 'mutual_aid' ? undefined : channel,
                    },
                  },
                  signal,
                })
              ).data!
      signal.throwIfAborted()
      const rows = page.items.map((item) =>
        'body' in item ? { ...item, body: item.body.slice(0, 320) } : item,
      )
      state.rows = more ? [...state.rows, ...rows] : rows
      state.next = page.next_cursor
      state.loaded = true
      v.set({ items: state.rows, more: !!state.next })
      loadPhotos(rows)
    }
    async function load() {
      const section =
        sections.find((s) => s.value === (v.query.section || v.form.section))?.value ??
        sections[0]?.value ??
        ''
      v.fill({
        section,
        channel: v.query.mine === '1' ? 'mine' : v.query.channel || v.form.channel || 'all',
      })
      v.set({ sections, channels, directory, extra: slotEntries('square.sections') })
      if (session.principal && v.school && has('community')) await metadata()
      await list()
    }
    return {
      load,
      async resume() {
        const state = stream()
        if (!state.loaded) return load()
        loadPhotos(state.rows)
      },
      more: () => list(true),
      async filter({ section, channel }) {
        v.query.mine = ''
        v.query.channel = ''
        v.query.section = section || v.form.section
        v.fill({ section: v.query.section, channel: channel || v.form.channel })
        v.set({ items: [], more: false })
        await list()
      },
    }
  }, { initial }),
)
