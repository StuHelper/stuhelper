import { screen, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { upload } from '../../runtime/files'
import type { Schema } from '../../runtime/session'
Page(
  screen('publish', (v) => {
    const path = { short_code: v.query.code },
      school = v.school
    let original: Schema['EditPost'] | undefined
    const ids: string[] = [],
      images: string[] = []
    return {
      async load() {
        const { data } = await api().GET('/api/v1/schools/{school}/community/meta', {
          params: { path: { school } },
        })
        v.set({
          allow: data!.allow_anonymous,
          edit: !!path.short_code,
          channels: options('community.', ['campus', 'market', 'team', 'errand', 'agency']),
        })
        v.fill({ channel: 'campus' })
        if (path.short_code) {
          const p = (await api().GET('/api/v1/community/posts/{short_code}', { params: { path } }))
            .data!
          if (!('body' in p)) return v.back()
          original = { expected_revision: p.revision }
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
        const aid = ['market', 'team', 'errand', 'agency'].includes(channel)
        const fields = {
          title,
          body,
          anonymous: !!v.flags.anonymous,
          media_asset_ids: ids,
          mutual_aid: aid ? { location, time_hint: time, contact_hint: contact } : undefined,
        }
        if (original)
          await api().PATCH('/api/v1/community/posts/{short_code}', {
            params: { path, ...mutation() },
            body: { ...original, ...fields },
          })
        else
          await api().POST('/api/v1/schools/{school}/community/posts', {
            params: { path: { school }, ...mutation() },
            body: { ...fields, channel, zone: aid ? 'mutual_aid' : 'square' },
          })
        v.back()
      },
    }
  }),
)
