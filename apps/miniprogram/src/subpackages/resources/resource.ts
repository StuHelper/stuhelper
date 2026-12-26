import { screen, favorite, violations } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'
import { myResource, overBatch, withdrawal } from './owner'
Page(
  screen('resource', (v) => {
    const short_code = v.query.code
    let resource: Schema['Resource']
    const params = () => ({ path: { id: resource.id }, ...mutation() })
    const revision = () => ({ expected_revision: resource.revision })
    const selected = () => resource.version.files.filter((file) => v.flags[file.id])
    function selection() {
      const files = selected()
      v.set({ count: files.length, over: overBatch(files) })
    }
    async function load() {
      resource =
        v.query.mine === '1'
          ? await myResource(short_code)
          : (
              await api().GET('/api/v1/resources/{short_code}', {
                params: { path: { short_code } },
              })
            ).data!
      const { state, version, mine } = resource
      const canDownload = state === 'published' && version.state === 'published'
      const batch = overBatch(version.files)
      v.fill(
        { category: 'wrong_info', reason: '' },
        Object.fromEntries(version.files.map((file) => [file.id, !batch])),
      )
      v.set({
        resource,
        canDownload,
        batch,
        categories: violations(),
        withdrawConfirm: withdrawal(resource),
        canEdit: mine && ['draft', 'published'].includes(state) && version.state !== 'pending',
        canWithdraw: mine && ['pending', 'published'].includes(state),
        request:
          mine && ['hidden', 'removed'].includes(state)
            ? 'appeal'
            : state === 'published'
              ? mine
                ? 'delete_request'
                : 'report'
              : '',
      })
      selection()
    }
    return {
      load,
      selection,
      conflict: load,
      async save() {
        await favorite('resource', resource.id)
        v.done('favorites.saved')
      },
      async withdraw() {
        await api().POST('/api/v1/resources/{id}/withdraw', { params: params(), body: revision() })
        v.back()
      },
      async remove() {
        if (resource.state !== 'draft') return
        await api().DELETE('/api/v1/resources/{id}', { params: params(), body: revision() })
        v.back()
      },
      async request({ kind }) {
        if (kind !== 'report' && kind !== 'appeal' && kind !== 'delete_request') return
        const reason = v.form.reason?.trim()
        if (!reason) return v.done('error.invalid')
        const { data } = await api().POST('/api/v1/resources/{id}/requests', {
          params: params(),
          body: { kind, reason, category: kind === 'report' ? v.form.category : undefined },
        })
        v.fill({ reason: '' })
        if (data?.task_id)
          await wx.showModal({
            title: t('mp.receipt'),
            content: data.task_id + '\n' + t('common.taskReceipt'),
            showCancel: false,
          })
        else v.done('resources.sent')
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
      async zip() {
        const files = selected()
        if (overBatch(files)) return v.done('resources.selectBatches')
        if (files.length < 2) return v.done('error.invalid')
        const school = resource.school
        const { data } = await api().POST('/api/v1/schools/{school}/resources/packages', {
          params: { path: { school }, ...mutation() },
          body: { file_ids: files.map((f) => f.id) },
          signal: v.signal,
        })
        v.signal.throwIfAborted()
        await v.files.archive(data!.download_path, school, data!.id)
      },
    }
  }),
)
