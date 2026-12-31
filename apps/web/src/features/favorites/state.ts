import {
  computed,
  inject,
  onScopeDispose,
  provide,
  shallowRef,
  watch,
  type InjectionKey,
} from 'vue'
import {
  useRuntime,
  useScopedMutation,
  useScopedPages,
  type QueryFunctionContext,
} from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'

export type Item = Schema['FavoriteItem']
export type Kind = Item['target_kind']
export type Folder = Schema['FavoriteFolder']
type Target = Schema['FavoriteTarget']
type Move = { target: Target; folder: string } | { ids: string[]; onMoved?: () => void }
type Request = {
  ctx: QueryFunctionContext
  resolve: (folder: string | null) => void
  reject: (error: unknown) => void
}
const key: InjectionKey<ReturnType<typeof provideFavorites>> = Symbol('favorites')
export function provideFavorites() {
  const { http, sessionEpoch, authSeq, client } = useRuntime()
  const move = shallowRef<Move>()
  const pending = new Map<Kind, Map<string, Request[]>>()
  const denied = new Map<string, unknown>()
  let activeSignal: AbortSignal | undefined
  function clearTransient() {
    move.value = undefined
    pending.clear()
    denied.clear()
    bindSignal()
  }
  // Rebind after each clear() so consecutive privilege shrinks within one session still clear latches.
  function bindSignal() {
    if (activeSignal === http.binarySignal) return
    activeSignal?.removeEventListener('abort', clearTransient)
    activeSignal = http.binarySignal
    if (activeSignal.aborted) {
      move.value = undefined
      pending.clear()
      denied.clear()
      return
    }
    activeSignal.addEventListener('abort', clearTransient, { once: true })
  }
  watch([sessionEpoch, authSeq, move], bindSignal, { immediate: true, flush: 'sync' })
  watch(sessionEpoch, () => denied.clear(), { flush: 'sync' })
  onScopeDispose(() => {
    activeSignal?.removeEventListener('abort', clearTransient)
    activeSignal = undefined
  })
  function markDenied(queryKey: readonly unknown[], error: unknown, previous?: unknown) {
    const key = JSON.stringify(queryKey)
    if (previous !== undefined) {
      // Drop late 403 body updates if manual retry, invalidation, or session clear removed the latch.
      if (denied.get(key) === previous) denied.set(key, error)
      return
    }
    denied.set(key, error)
  }
  function clearDenied(queryKey: readonly unknown[]) {
    denied.delete(JSON.stringify(queryKey))
  }
  async function flush(kind: Kind, batch: Map<string, Request[]>, signal: AbortSignal) {
    if (pending.get(kind) === batch) pending.delete(kind)
    try {
      signal.throwIfAborted()
      const contexts = [...batch.values()].flatMap((list) => list.map((r) => r.ctx))
      const { data } = await http.api(contexts).GET('/api/v1/favorites/items', {
        params: { query: { kind, target_ids: [...batch.keys()].join(','), limit: 100 } },
        signal,
      })
      signal.throwIfAborted()
      const folders = new Map(data!.items.map((i) => [i.target_id, i.folder_id]))
      for (const [id, requests] of batch)
        for (const r of requests) r.resolve(folders.get(id) ?? null)
    } catch (e) {
      for (const requests of batch.values()) for (const r of requests) r.reject(e)
    }
  }
  function lookup(kind: Kind, id: string, ctx: QueryFunctionContext) {
    const existing = denied.get(JSON.stringify(ctx.queryKey))
    if (existing) return Promise.reject(existing)
    let batch = pending.get(kind)
    if (!batch || (!batch.has(id) && batch.size >= 100)) {
      const next = new Map<string, Request[]>()
      const signal = http.binarySignal
      pending.set(kind, next)
      queueMicrotask(() => void flush(kind, next, signal))
      batch = next
    }
    const requests = batch.get(id) ?? []
    batch.set(id, requests)
    return new Promise<string | null>((resolve, reject) => requests.push({ ctx, resolve, reject }))
  }
  const invalidate = () => {
    denied.clear()
    return Promise.all(
      ['favorite-status', 'favorite-items', 'favorite-folders'].map((name) =>
        client.invalidateQueries({ queryKey: [name] }),
      ),
    )
  }
  const state = { lookup, move, invalidate, markDenied, clearDenied }
  provide(key, state)
  return state
}
export function useFavorites() {
  return inject(key)!
}

export function useFolders() {
  const pages = useScopedPages<Schema['FavoriteFolders']>({
    name: 'favorite-folders',
    args: () => null,
    load: async (api, cursor) =>
      (await api().GET('/api/v1/favorites/folders', { params: { query: { cursor } } })).data!,
  })
  return {
    ...pages,
    folders: computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? []),
  }
}

export function useFavoriteChange() {
  const { invalidate } = useFavorites()
  return useScopedMutation<
    | { action: 'set' | 'remove'; target: Target; folder?: string }
    | { action: 'batch'; ids: string[]; folder?: string }
    | { action: 'refresh'; id: string }
  >(async (http, input, key) => {
    const api = http.api()
    const header = { 'Idempotency-Key': key }
    const params = { header }
    if (input.action === 'refresh')
      await api.POST('/api/v1/favorites/items/{id}/refresh', {
        params: { header, path: { id: input.id } },
      })
    else if (input.action === 'batch') {
      if (input.folder)
        await api.POST('/api/v1/favorites/items/batch-move', {
          params,
          body: { folder_id: input.folder, item_ids: input.ids },
        })
      else
        await api.POST('/api/v1/favorites/items/batch-remove', {
          params,
          body: { item_ids: input.ids },
        })
    } else if (input.action === 'set')
      await api.POST('/api/v1/favorites/targets/set', {
        params,
        body: { ...input.target, folder_id: input.folder },
      })
    else await api.POST('/api/v1/favorites/targets/remove', { params, body: input.target })
    await invalidate()
  })
}
