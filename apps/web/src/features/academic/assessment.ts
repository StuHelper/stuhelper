import type { AssessmentMethod } from './api'

export const assessmentMethods = ['closed_book', 'open_book', 'project_or_paper', 'presentation', 'mixed'] as const satisfies readonly AssessmentMethod[]
