import { screen, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { upload } from '../../runtime/files'
import type { Schema } from '../../runtime/session'
import { categories } from './taxonomy'
Page(
  screen('upload', (v) => {
    const school = v.school,
      ids: string[] = [],
      files: string[] = []
    let draft: Schema['Receipt'] | undefined
    const submitKey = mutation()
    async function search() {
      const { data } = await api().GET('/api/v1/schools/{school}/courses', {
        params: {
          path: { school },
          query: { q: v.form.q || undefined, id: !v.form.q ? v.query.id || undefined : undefined },
        },
      })
      v.set({ courses: data!.items.map((c) => ({ label: c.name, value: c.id })) })
    }
    return {
      async load() {
        v.fill({ course: v.query.id || '', origin: 'original' })
        v.set({
          origins: options('resources.', ['original', 'known', 'unknown']),
          categories: await categories(school),
        })
        await search()
      },
      search,
      async choose() {
        const file = await v.pick()
        ids.push(
          await upload(file, school, 'resource_file', v.signal, (n) =>
            v.set({ progress: Math.round((n * 100) / file.size) }),
          ),
        )
        files.push(file.name)
        v.set({ files })
      },
      async submit() {
        const f = v.form
        draft ??= (
          await api().POST('/api/v1/schools/{school}/resources', {
            params: { path: { school }, ...mutation() },
            body: {
              category_id: f.category,
              course_id: f.course,
              title: f.title,
              description: f.description,
              media_asset_ids: ids,
              origin_kind: f.origin as Schema['Edit']['origin_kind'],
              ...(f.origin === 'known'
                ? { origin_author: f.author, origin_license: f.license, origin_source: f.source }
                : {}),
            },
          })
        ).data!
        v.signal.throwIfAborted()
        await api().POST('/api/v1/resources/{id}/submit', {
          params: { path: { id: draft.id }, ...submitKey },
          body: { expected_revision: draft.revision },
        })
        v.back()
      },
    }
  }),
)
