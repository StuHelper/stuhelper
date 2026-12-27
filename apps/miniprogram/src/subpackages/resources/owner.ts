import { HttpError } from '@stuhelper/client-core'
import { api, http, mutation } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
type Resource = Schema['Resource']
type File = Schema['ResourceFile']
export async function myResource(short_code: string, signal?: AbortSignal) {
  if (!short_code) throw new HttpError(400, 'invalid')
  const { data } = await api().GET('/api/v1/me/resources', {
    params: { query: { short_code } },
    signal,
  })
  const row = data?.items?.find((r) => r.short_code === short_code && r.mine)
  if (!row) throw new HttpError(404, 'not_found')
  return row
}

function withdrawal(r: Resource) {
  if (r.state === 'pending') return ['withdraw', 'confirmWithdrawSubmission']
  if (r.version.state === 'pending') return ['withdrawEdit', 'confirmWithdrawEdit']
  if (r.version.state === 'draft') return ['withdrawWithDraft', 'confirmWithdrawWithDraft']
  return ['withdrawPublication', 'confirmWithdraw']
}
export function resourceState(r: Resource) {
  const { state, version, mine } = r
  const [action, confirm] = withdrawal(r)
  const locked = r.entitlement?.unlocked === false && !r.entitlement.covered_by_plan
  return {
    locked,
    canDownload: state === 'published' && version.state === 'published',
    canEdit: mine && ['draft', 'published'].includes(state) && version.state !== 'pending',
    canWithdraw: mine && ['pending', 'published'].includes(state),
    withdrawLabel: 'resources.' + action,
    withdrawConfirm: 'resources.' + confirm,
    stateKey:
      'resources.' + (state === 'draft' && version.state === 'rejected' ? 'rejected' : state),
    request:
      mine && ['hidden', 'removed'].includes(state)
        ? 'appeal'
        : state === 'published'
          ? mine
            ? 'delete_request'
            : 'report'
          : '',
  }
}
export async function changeResource(v: View, r: Resource, remove: boolean) {
  const info = resourceState(r)
  if (!r.mine || (remove ? r.state !== 'draft' : !info.canWithdraw)) return false
  const title = r.version.title
  const detail =
    r.state === 'published' && r.version.state === 'rejected'
      ? 'resources.confirmWithdrawRejectedEditDetail'
      : info.withdrawConfirm + 'Detail'
  const answer = await wx.showModal({
    title: t(remove ? 'resources.confirmDelete' : info.withdrawConfirm),
    content: remove ? title : t(detail, { title }),
    confirmText: t('common.confirm'),
    cancelText: t('common.cancel'),
  })
  v.signal.throwIfAborted()
  if (!answer.confirm) return false
  const input = {
    params: { path: { id: r.id }, ...mutation() },
    body: { expected_revision: r.revision },
    signal: v.signal,
  }
  if (remove) await api().DELETE('/api/v1/resources/{id}', input)
  else await api().POST('/api/v1/resources/{id}/withdraw', input)
  v.signal.throwIfAborted()
  return true
}
export async function request(
  v: View,
  r: Resource,
  kind: string,
  reason: string,
  category?: string,
) {
  if (
    (kind !== 'report' && kind !== 'appeal' && kind !== 'delete_request') ||
    resourceState(r).request !== kind
  )
    return
  if (!reason || [...reason].length > 500) return v.done('error.invalid')
  const { data } = await api().POST('/api/v1/resources/{id}/requests', {
    params: { path: { id: r.id }, ...mutation() },
    body: { kind, reason, category: kind === 'report' ? category : undefined },
    signal: v.signal,
  })
  v.signal.throwIfAborted()
  v.fill({ reason: '' })
  if (data?.task_id)
    await wx.showModal({
      title: t('mp.receipt'),
      content: data.task_id + '\n' + t('common.taskReceipt'),
      showCancel: false,
    })
  else v.done('resources.sent')
}
export function overBatch(files: Pick<File, 'size_bytes'>[]) {
  return (
    files.length > 50 ||
    files.some((f) => !Number.isSafeInteger(f.size_bytes) || f.size_bytes <= 0) ||
    files.reduce((sum, f) => sum + f.size_bytes, 0) > 2 * 1024 ** 3
  )
}
export async function packageFiles(v: View, school: string, files: File[]) {
  if (overBatch(files)) return v.done('resources.selectBatches')
  const ids = files.map((f) => f.id)
  if (!ids.length || ids.some((id) => !id) || new Set(ids).size !== ids.length)
    return v.done('error.invalid')
  const signal = AbortSignal.any([v.signal, http.binarySignal])
  const { data } = await api().POST('/api/v1/schools/{school}/resources/packages', {
    params: { path: { school }, ...mutation() },
    body: { file_ids: ids },
    signal,
  })
  signal.throwIfAborted()
  await v.files.archive(data!.download_path, school, data!.id)
}
