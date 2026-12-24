import { api } from '../../runtime/http'
import { ui } from '../../runtime/i18n'
export async function categories(school: string) {
  const { data } = await api().GET('/api/v1/schools/{school}/resources/meta', {
    params: { path: { school } },
  })
  return data!.categories
    .filter((c) => c.id && c.status === 'active')
    .map((c) => ({ value: c.id, label: c.names[ui.loadedLocale] || c.names['zh-CN'] || c.slug }))
}
