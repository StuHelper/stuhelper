import { VIOLATION_CATEGORIES as violationCategories } from '@stuhelper/client-core'
export { violationCategories }
export type ViolationCategory = (typeof violationCategories)[number]

/** The same categories in contract order, grouped for the picker. */
export const violationGroups: readonly {
  id: 'unlawful' | 'personal' | 'rights' | 'campus' | 'quality'
  categories: readonly ViolationCategory[]
}[] = [
  { id: 'unlawful', categories: violationCategories.slice(0, 6) },
  { id: 'personal', categories: violationCategories.slice(6, 11) },
  { id: 'rights', categories: violationCategories.slice(11, 13) },
  { id: 'campus', categories: violationCategories.slice(13, 17) },
  { id: 'quality', categories: violationCategories.slice(17) },
]
