import {
  MutationCache,
  QueryCache,
  QueryClient,
  type Query,
  type QueryFunctionContext,
  type QueryClientConfig,
} from '@tanstack/query-core'

const sensitive = new WeakSet<Query>()
export function markNoStore(ctx: QueryFunctionContext) {
  const q = ctx.client.getQueryCache().find({ queryKey: ctx.queryKey })
  if (q) {
    sensitive.add(q)
    q.gcTime = 0
    q.options.gcTime = 0
  }
}
export function purgeQueryCache(cache: QueryCache) {
  // Keep mounted observers attached. A cancelled fetch must never restore pre-purge data.
  for (const q of cache.getAll()) {
    void q.cancel({ silent: true })
    q.setState({ data: undefined, dataUpdatedAt: 0, fetchStatus: 'idle' })
    if (!q.getObserversCount()) cache.remove(q)
  }
}
export function createScopedQueryClient<T extends QueryClient = QueryClient>(
  factory?: (config: QueryClientConfig) => T,
  onAuthError?: (status: 401 | 403) => void,
) {
  function onError(error: unknown) {
    if (!error || typeof error !== 'object' || !('status' in error)) return
    if ('handled' in error && error.handled) return
    if (error.status !== 401 && error.status !== 403) return
    purgeQueryCache(cache)
    onAuthError?.(error.status)
  }
  const cache = new QueryCache({ onError })
  cache.subscribe((event) => {
    const q = event.query
    if (!sensitive.has(q) || event.type === 'removed') return
    q.gcTime = 0
    q.options.gcTime = 0
    if (!q.getObserversCount() && q.state.fetchStatus === 'idle') cache.remove(q)
  })
  const config: QueryClientConfig = {
    queryCache: cache,
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: { retry: false, refetchOnWindowFocus: false },
      mutations: { gcTime: 0, networkMode: 'always', retry: false },
    },
  }
  return factory ? factory(config) : new QueryClient(config)
}
