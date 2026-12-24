import { screen, favorite } from '../../runtime/page'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
Page(
  screen('resource', (v) => {
    const short_code = v.query.code
    let resource: Schema['Resource']
    return {
      async load() {
        resource = (
          await api().GET('/api/v1/resources/{short_code}', { params: { path: { short_code } } })
        ).data!
        v.set({ resource })
      },
      async save() {
        await favorite('resource', resource.id)
        v.done('favorites.saved')
      },
      async download({ id }) {
        const file = resource.version.files.find((x) => x.id === id)!
        const { data } = await api().POST(
          '/api/v1/resources/{short_code}/files/{file_id}/download-ticket',
          {
            params: { path: { short_code, file_id: id }, query: { school: resource.school } },
          },
        )
        await v.preview(data!.download_path, file.mime_type, file.size_bytes, file.display_name)
      },
    }
  }),
)
