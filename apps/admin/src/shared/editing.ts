import { HttpError } from '@stuhelper/client-core'

export const isConflict = (error: unknown) =>
  error instanceof HttpError && (error.status === 409 || error.code === 'conflict')

export function retryPages(query: {
  isFetchNextPageError: { value: boolean }
  fetchNextPage: () => Promise<unknown>
  refetch: () => Promise<unknown>
}) {
  return query.isFetchNextPageError.value ? query.fetchNextPage() : query.refetch()
}
