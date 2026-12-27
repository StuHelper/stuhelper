import { HttpError } from '@stuhelper/client-core'
import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import type { ImageBinding } from './ast'
import { dateLabel, privateApi, retryable, workState } from './common'
import { uuid } from './identifiers'
import { media } from './media'

export function proposalPanel(v: View) {
  const { signal, school } = v
  const pictures = media(v, 'proposalImages')
  const withdraw = retryable(signal)
  let item: Schema['WikiSubmission'] | undefined
  signal.addEventListener('abort', () => { item = undefined })

  function project() {
    if (!item) return
    v.set({ proposalDate: dateLabel(item.submitted_at) })
  }
  function clear() {
    item = undefined
    pictures.clear()
    v.set({ proposal: null, proposalDate: '', proposalImages: {} })
  }
  async function load(code: string, id?: string) {
    clear()
    if (!id) return
    if (!uuid.test(id)) throw new HttpError(400, 'invalid')
    const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/me/submissions/{id}', {
      params: { path: { school, id } }, signal,
    })
    signal.throwIfAborted()
    if (!data || data.short_code !== code || data.id !== id)
      throw new HttpError(400, 'invalid')
    item = data
    project()
    const images = [...new Set(data.image_ids ?? [])].filter((asset) => uuid.test(asset))
    const { title, summary, state, decision_action, submitted_at, ticket_no, markdown } = data
    v.set({
      proposal: { title, summary, state, decision_action, submitted_at, ticket_no, markdown, images, label: workState(data) },
    }, () => {
      if (signal.aborted || item !== data) return
      const bindings = new Map<string, ImageBinding>()
      images.forEach((asset_id) => bindings.set(asset_id, { kind: 'proposal', id, asset: { asset_id } }))
      pictures.mount(new Map(images.map((asset, index) => [asset, [index]])), bindings)
    })
  }
  return {
    load,
    project,
    clear,
    retryImage: pictures.retry,
    async withdraw() {
      if (!item || item.state !== 'waiting') return
      const { id } = item
      await withdraw(id, (params) => privateApi().POST('/api/v1/schools/{school}/wiki/me/submissions/{id}/withdraw', {
        params: { path: { school, id }, ...params }, signal,
      }))
      clear()
      v.done('wiki.withdrawn')
      return id
    },
  }
}
