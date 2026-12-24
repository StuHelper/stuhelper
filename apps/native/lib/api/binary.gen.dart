// Generated from OpenAPI. Do not edit.
enum BinaryEndpoint {
  previewManagedCommunityImage('GET', '/api/v1/admin/community/managed/{id}/images/{asset_id}/preview'),
  previewCommunityImage('GET', '/api/v1/admin/community/posts/{id}/images/{asset_id}/preview'),
  previewAdminResourceFile('GET', '/api/v1/admin/resources/versions/{version_id}/files/{file_id}/preview'),
  previewManagedResourceFile('GET', '/api/v1/admin/resources/{id}/versions/{version_id}/files/{file_id}/preview'),
  getCommunityImage('GET', '/api/v1/community/posts/{short_code}/images/{asset_id}'),
  uploadPATCH('PATCH', '/api/v1/media/uploads/{id}/content'),
  uploadPUT('PUT', '/api/v1/media/uploads/{id}/content'),
  downloadResourceFile('GET', '/api/v1/resources/{short_code}/files/{file_id}/download'),
  previewResourceFile('GET', '/api/v1/resources/{short_code}/files/{file_id}/preview'),
  downloadResourcePackage('GET', '/api/v1/schools/{school}/resources/packages/{id}/download');

  const BinaryEndpoint(this.method, this.template);
  final String method;
  final String template;
}
