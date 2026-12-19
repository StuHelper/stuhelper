import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import { useRoute, useRouter } from 'vue-router'
import type { components } from '@stuhelper/client-core'
import { computed } from 'vue'

export type Scope = Omit<components['schemas']['Grant'], 'permission'>
export const filterFields = ['campus', 'module', 'group_id'] as const
export const dimensions = ['school', ...filterFields] as const

export function covers(grant: Scope, target: Scope) {
  return dimensions.every((k) => grant[k] === '*' || grant[k] === target[k])
}
export function schoolScope(school = ''): Scope {
  return { school: school || '*', campus: '*', module: '*', group_id: '*' }
}
export function useFilter(requiredModule?: string) {
  const { principal } = useRuntime()
  const route = useRoute()
  const router = useRouter()
  const selectedSchool = useSchoolScope()
  function resolveScope(value: string) {
    const scope = schoolScope(value)
    const permission = route.meta.permission
    const grants =
      principal.value?.grants.filter(
        (g) =>
          g.permission === permission &&
          (g.school === '*' || g.school === scope.school) &&
          (!requiredModule ||
            (g.group_id === '*' && (g.module === '*' || g.module === requiredModule))),
      ) ?? []
    if (grants.length && !grants.some((g) => covers(g, scope))) {
      const { campus, module, group_id } = grants[0]
      Object.assign(scope, { campus, module, group_id })
    }
    return scope
  }
  return computed<Scope>({
    get() {
      const scope = resolveScope(selectedSchool.value)
      for (const key of filterFields) {
        const value = route.query[key]
        if (typeof value === 'string') scope[key] = value.trim() || '*'
      }
      return scope
    },
    set({ campus, module, group_id }) {
      void router.replace({
        query: { ...route.query, campus, module, group_id },
        hash: route.hash,
      })
    },
  })
}
