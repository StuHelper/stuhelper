import { screen, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { myPost } from './owner'
import { upload } from '../../runtime/files'
import { t } from '../../runtime/i18n'
import { publishSession, session, type Schema } from '../../runtime/session'

const CORE_CHANNELS = ['campus', 'market', 'team', 'errand', 'agency'] as const

Page(
  screen('publish', (v) => {
    const path = { short_code: v.query.code },
      school = v.school
    let original: Schema['EditPost'] | undefined
    let linkedKind = v.query.linked_kind || undefined
    let linkedId = v.query.linked_id || undefined
    let channelZones: Record<string, 'square' | 'mutual_aid'> = {
      campus: 'square',
      market: 'mutual_aid',
      team: 'mutual_aid',
      errand: 'mutual_aid',
      agency: 'mutual_aid',
    }
    const ids: string[] = [],
      images: string[] = []
    return {
      async load() {
        const { data } = await api().GET('/api/v1/schools/{school}/community/meta', {
          params: { path: { school } },
          signal: v.signal,
        })
        v.signal.throwIfAborted()
        if (school === session.school) {
          session.postsEnabled = data!.posts_enabled
          publishSession()
        }
        if (data!.posts_enabled === false) return v.set({ disabled: true })
        const extChannels = (data?.extension_channels ?? []).filter(
          (spec) => !(CORE_CHANNELS as readonly string[]).includes(spec.channel),
        )
        channelZones = {
          campus: 'square',
          market: 'mutual_aid',
          team: 'mutual_aid',
          errand: 'mutual_aid',
          agency: 'mutual_aid',
        }
        for (const spec of extChannels) {
          channelZones[spec.channel] = spec.zone === 'mutual_aid' ? 'mutual_aid' : 'square'
        }
        const channels = [
          ...options('community.', CORE_CHANNELS),
          ...extChannels.map((spec) => ({
            value: spec.channel,
            label: t(spec.label_key || 'community.' + spec.channel),
          })),
        ]
        v.set({
          allow: data!.allow_anonymous,
          edit: !!path.short_code,
          channels,
          channelZones,
        })
        const initialChannel =
          v.query.channel && Object.hasOwn(channelZones, v.query.channel)
            ? v.query.channel
            : 'campus'
        v.fill({ channel: initialChannel })
        if (path.short_code) {
          const p =
            v.query.mine === '1'
              ? await myPost(path.short_code, v.signal)
              : (await api().GET('/api/v1/community/posts/{short_code}', { params: { path } }))
                  .data!
          if (!('body' in p)) return v.back()
          original = { expected_revision: p.revision }
          linkedKind = p.linked_kind || undefined
          linkedId = p.linked_id || undefined
          v.fill(
            {
              title: p.title,
              body: p.body,
              channel: p.channel,
              location: p.mutual_aid?.location || '',
              time: p.mutual_aid?.time_hint || '',
              contact: p.mutual_aid?.contact_hint || '',
            },
            { anonymous: p.anonymous },
          )
          ids.length = 0
          images.length = 0
          ids.push(...p.images.map((i) => i.media_asset_id))
          images.push(...p.images.map((i) => i.mime_type))
          v.set({ images })
        }
      },
      async image() {
        const f = await v.pick(true)
        ids.push(
          await upload(f, school, 'community_image', v.signal, (n) =>
            v.set({ progress: Math.round((n * 100) / f.size) }),
          ),
        )
        images.push(f.name)
        v.set({ images })
      },
      async submit() {
        const { title, body, location, time, contact } = v.form
        const channel = v.form.channel as Schema['NewPost']['channel']
        const zone = channelZones[channel] ?? (channel === 'campus' ? 'square' : 'mutual_aid')
        const aid = zone === 'mutual_aid'
        const linked =
          linkedKind && linkedId ? { linked_kind: linkedKind, linked_id: linkedId } : {}
        const fields = {
          title,
          body,
          anonymous: !!v.flags.anonymous,
          media_asset_ids: ids,
          mutual_aid: aid ? { location, time_hint: time, contact_hint: contact } : undefined,
          ...linked,
        }
        if (original)
          await api().PATCH('/api/v1/community/posts/{short_code}', {
            params: { path, ...mutation() },
            body: { ...original, ...fields },
          })
        else
          await api().POST('/api/v1/schools/{school}/community/posts', {
            params: { path: { school }, ...mutation() },
            body: { ...fields, channel, zone },
          })
        v.back()
      },
    }
  }),
)
