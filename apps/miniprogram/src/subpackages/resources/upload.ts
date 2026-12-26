import { screen, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { upload } from '../../runtime/files'
import type { Schema } from '../../runtime/session'
import { t } from '../../runtime/i18n'
import { myResource } from './owner'
import { resourceOptions } from './taxonomy'
Page(
  screen('upload', (v) => {
    const school = v.school,
      ids: string[] = [],
      files: string[] = []
    let originalResource: Schema['Resource'] | undefined
    let base: Schema['Receipt'] | undefined
    let draft: Schema['Receipt'] | undefined
    let license: Schema['Meta']['upload_license']
    let submitKey = mutation()
    async function loadOptions() {
      v.fill({}, { accepted: false })
      license = undefined
      v.set({ license: null })
      const options = await resourceOptions(school)
      license = options.uploadLicense
      v.set({
        categories: options.categories,
        license: license ?? null,
        agreement: t('consent.agree', { name: t('resources.uploadLicense') }),
        version: license ? t('consent.version', { version: license.version }) : '',
      })
    }
    async function search() {
      const { data } = await api().GET('/api/v1/schools/{school}/courses', {
        params: {
          path: { school },
          query: {
            q: v.form.q || undefined,
            id: !v.form.q ? v.form.course || v.query.id || undefined : undefined,
          },
        },
      })
      v.set({ courses: data!.items.map((c) => ({ label: c.name, value: c.id })) })
    }
    return {
      async load() {
        if (v.query.code && !originalResource) {
          const r = await myResource(v.query.code)
          if (
            r.school !== school ||
            !['draft', 'published'].includes(r.state) ||
            r.version.state === 'pending'
          )
            return v.back()
          const version = r.version
          if (version.files.some((file) => !file.media_asset_id)) return v.done('error.invalid')
          originalResource = r
          base = { id: r.id, short_code: r.short_code, revision: r.revision, state: r.state }
          for (const file of version.files) {
            ids.push(file.media_asset_id!)
            files.push(file.display_name)
          }
          v.fill({
            course: r.course_id,
            title: version.title,
            category: version.category_id,
            description: version.description ?? '',
            origin: version.origin_kind,
            author: version.origin_author ?? '',
            license: version.origin_license ?? '',
            source: version.origin_source ?? '',
            access: version.access,
          })
          v.set({ files, locked: r.state === 'published' })
        }
        v.fill({ access: v.form.access || 'public' })
        v.set({ levels: options('resources.', ['public', 'restricted']) })
        v.fill({ course: v.form.course || v.query.id || '', origin: v.form.origin || 'original' })
        v.set({ origins: options('resources.', ['original', 'known', 'unknown']) })
        await loadOptions()
        await search()
      },
      async conflict() {
        // A changed license can also reject submission of an already saved draft.
        if (draft) {
          base = draft
          draft = undefined
          submitKey = mutation()
        }
        await loadOptions()
      },
      changeOrigin() {
        v.fill({}, { accepted: false })
      },
      search,
      remove({ index }) {
        ids.splice(Number(index), 1)
        files.splice(Number(index), 1)
        v.set({ files })
      },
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
        const original = f.origin === 'original'
        if (v.query.code && !originalResource) return
        if (original && (!license || !v.flags.accepted)) return
        if (!draft) {
          const body: Schema['Edit'] = {
            access: f.access === 'restricted' ? 'restricted' : 'public',
            directory_id: originalResource?.directory_id,
            teacher_id: originalResource?.teacher_id,
            term_id: originalResource?.term_id,
            tags: originalResource?.version.tags,
            attributes: originalResource?.version.attributes,
            category_id: f.category,
            course_id: f.course,
            title: f.title,
            description: f.description,
            media_asset_ids: ids,
            origin_kind: f.origin as Schema['Edit']['origin_kind'],
            upload_license_version: original ? license?.version : undefined,
            upload_license_digest: original ? license?.digest : undefined,
            ...(f.origin === 'known'
              ? { origin_author: f.author, origin_license: f.license, origin_source: f.source }
              : {}),
          }
          const result = base
            ? await api().PUT('/api/v1/resources/{id}', {
                params: { path: { id: base.id }, ...mutation() },
                body: { ...body, expected_revision: base.revision },
              })
            : await api().POST('/api/v1/schools/{school}/resources', {
                params: { path: { school }, ...mutation() },
                body,
              })
          draft = result.data!
        }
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
