import { useScopedQuery } from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'

export function useAuthorResource(code: () => string) {
  return useScopedQuery('resource-edit', async (api) => {
    const short_code = code()
    if (!short_code) return null
    const { data } = await api().GET('/api/v1/me/resources', { params: { query: { short_code } } })
    return data?.items.find((row) => row.short_code === short_code) ?? null
  }, code)
}

export function canEditResource(row: Schema['Resource']) {
  return ['draft', 'published'].includes(row.state) && row.version.state !== 'pending'
}
