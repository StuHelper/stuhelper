import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import { useRoute } from 'vue-router'
import type { components } from '@stuhelper/client-core'
import { ref, watch } from 'vue'

export type Scope = Omit<components['schemas']['Grant'], 'permission'>
export const dimensions = ['school', 'campus', 'module', 'group_id'] as const

export function covers(grant: Scope, target: Scope) {
  return dimensions.every((k) => grant[k] === '*' || grant[k] === target[k])
}
export function schoolScope(school = ''): Scope {
  return { school: school || '*', campus: '*', module: '*', group_id: '*' }
}
export function useFilter() {
  const { principal } = useRuntime()
  const route = useRoute()
  const selectedSchool = useSchoolScope()
  function resolveScope(value: string) {
    const scope = schoolScope(value)
    const permission = route.meta.permission
    const grants =
      principal.value?.grants.filter(
        (g) => g.permission === permission && (g.school === '*' || g.school === scope.school),
      ) ?? []
    if (grants.length && !grants.some((g) => covers(g, scope))) {
      const { campus, module, group_id } = grants[0]
      Object.assign(scope, { campus, module, group_id })
    }
    return scope
  }
  const filter = ref<Scope>(resolveScope(selectedSchool.value))
  watch(selectedSchool, (value) => {
    filter.value = resolveScope(value)
  })
  return filter
}
