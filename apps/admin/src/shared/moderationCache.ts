import { useRuntime } from '@stuhelper/vue-core'

export function useInvalidateModeration() {
  const { client } = useRuntime()
  return (updatedDetail = false) =>
    Promise.all(
      [
        'admin-decision',
        'admin-decision-history',
        'admin-moderation',
        'admin-moderation-summary',
        'admin-overview',
        'admin-community',
        'admin-resources',
        'admin-resource-detail',
      ].map((name) =>
        client.invalidateQueries({
          queryKey: [name],
          refetchType: updatedDetail && name === 'admin-decision' ? 'none' : 'active',
        }),
      ),
    )
}
