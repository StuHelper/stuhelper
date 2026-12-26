import { api } from '../../runtime/http'
import { ui } from '../../runtime/i18n'
export async function resourceOptions(school: string) {
  const { data } = await api().GET('/api/v1/schools/{school}/resources/meta', {
    params: { path: { school } },
  })
  const categories = data!.categories
    .filter((c) => c.id && c.status === 'active')
    .map((c) => ({ value: c.id, label: c.names[ui.loadedLocale] || c.names['zh-CN'] || c.slug }))
  return { categories, uploadLicense: data!.upload_license }
}
