export const reviewPermissions = {
  module: 'reviews',
  moderate: 'reviews.moderate',
  revealAuthor: 'reviews.author.read',
} as const

export const reviewRoutes = {
  list: '/api/v1/admin/reviews',
  detail: '/api/v1/admin/reviews/{id}',
  decisions: '/api/v1/admin/reviews/{id}/decisions',
  moderate: '/api/v1/admin/reviews/{id}/moderate',
  reveal: (id: string) => '/api/v1/admin/reviews/' + id + '/author-reveal',
} as const
