import type { components } from '@stuhelper/client-core'
import { useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'

export type Schema = components['schemas']
export type PublicLegalDocument = Schema['PublicLegalDocument']
export type PublicLegalVersionSummary = Schema['PublicLegalVersionSummary']
export type ReadingStatus = Schema['ReadingStatus']

export function usePublicLegalDocument(slug: () => string, version?: () => string | undefined) {
  const { locale } = useRuntime()
  return useScopedQuery(
    'legal-doc',
    async (api) => {
      const currentSlug = slug()
      if (!currentSlug) return null
      const v = version?.()
      if (v) {
        return (
          await api().GET('/api/v1/legal/documents/{slug}/versions/{version}', {
            params: { path: { slug: currentSlug, version: v }, query: { locale: locale.value } },
          })
        ).data!
      }
      return (
        await api().GET('/api/v1/legal/documents/{slug}', {
          params: { path: { slug: currentSlug }, query: { locale: locale.value } },
        })
      ).data!
    },
    () => [slug(), version?.() ?? '', locale.value],
  )
}

export function usePublicLegalVersions(slug: () => string) {
  return useScopedQuery(
    'legal-versions',
    async (api) =>
      (
        await api().GET('/api/v1/legal/documents/{slug}/versions', {
          params: { path: { slug: slug() } },
        })
      ).data!,
    slug,
  )
}

export function useLegalReadingStatus(slug: () => string) {
  const { locale } = useRuntime()
  return useScopedQuery(
    'legal-reading',
    async (api) =>
      (
        await api().GET('/api/v1/legal/reading/{slug}', {
          params: { path: { slug: slug() }, query: { locale: locale.value } },
        })
      ).data!,
    () => [slug(), locale.value],
  )
}

export function useStartLegalReading() {
  const { locale } = useRuntime()
  return useScopedMutation<string, ReadingStatus>(async (http, slug) => {
    const { data } = await http.api().POST('/api/v1/legal/reading/{slug}/start', {
      params: { path: { slug } },
      body: { locale: locale.value },
    })
    return data!
  })
}

export function useConfirmLegalReading() {
  const { client, locale } = useRuntime()
  return useScopedMutation<
    { slug: string; version: string; digest: string; scrolled_to_end: boolean },
    ReadingStatus
  >(async (http, input) => {
    const { data } = await http.api().PUT('/api/v1/legal/reading/{slug}/confirm', {
      params: { path: { slug: input.slug } },
      body: {
        version: input.version,
        digest: input.digest,
        scrolled_to_end: input.scrolled_to_end,
        locale: locale.value,
      },
    })
    await client.invalidateQueries({ queryKey: ['legal-reading'] })
    return data!
  })
}
