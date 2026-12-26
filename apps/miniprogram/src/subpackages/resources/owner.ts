import { HttpError } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
export async function myResource(short_code: string) {
  if (!short_code) throw new HttpError(400, 'invalid')
  const { data } = await api().GET('/api/v1/me/resources', { params: { query: { short_code } } })
  const row = data?.items?.find((r) => r.short_code === short_code && r.mine)
  if (!row) throw new HttpError(404, 'not_found')
  return row
}

export function withdrawal(r: Schema['Resource']) {
  if (r.state === 'pending') return 'resources.confirmWithdrawSubmission'
  if (r.version.state === 'pending') return 'resources.confirmWithdrawEdit'
  if (r.version.state === 'draft') return 'resources.confirmWithdrawWithDraft'
  return 'resources.confirmWithdraw'
}
export function overBatch(files: Pick<Schema['ResourceFile'], 'size_bytes'>[]) {
  return files.length > 50 || files.reduce((sum, f) => sum + f.size_bytes, 0) > 2 * 1024 ** 3
}
