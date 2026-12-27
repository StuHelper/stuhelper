// Generated from OpenAPI. Do not edit.
enum BinaryEndpoint {
  previewManagedCommunityImage('GET', '/api/v1/admin/community/managed/{id}/images/{asset_id}/preview'),
  previewCommunityImage('GET', '/api/v1/admin/community/posts/{id}/images/{asset_id}/preview'),
  downloadAdminFeedbackAttachment('GET', '/api/v1/admin/feedback/tickets/{id}/attachments/{att_id}'),
  previewPendingProfileAvatar('GET', '/api/v1/admin/profiles/{id}/pending-avatar'),
  previewAdminResourceFile('GET', '/api/v1/admin/resources/versions/{version_id}/files/{file_id}/preview'),
  previewManagedResourceFile('GET', '/api/v1/admin/resources/{id}/versions/{version_id}/files/{file_id}/preview'),
  previewAdminWikiTaskImage('GET', '/api/v1/admin/schools/{school}/wiki/tasks/{id}/images/{asset_id}'),
  previewTeacherHomepageRequestPhoto('GET', '/api/v1/admin/teacher-homepage/requests/{task_id}/photo'),
  getCommunityImage('GET', '/api/v1/community/posts/{short_code}/images/{asset_id}'),
  exportMyScheduleIcs('GET', '/api/v1/me/schedule/terms/{term_id}/calendar.ics'),
  uploadPATCH('PATCH', '/api/v1/media/uploads/{id}/content'),
  uploadPUT('PUT', '/api/v1/media/uploads/{id}/content'),
  downloadResourceFile('GET', '/api/v1/resources/{short_code}/files/{file_id}/download'),
  previewResourceFile('GET', '/api/v1/resources/{short_code}/files/{file_id}/preview'),
  downloadResourcePackage('GET', '/api/v1/schools/{school}/resources/packages/{id}/download'),
  getTeacherHomepageBodyImage('GET', '/api/v1/schools/{school}/teachers/{short_code}/homepage/images/{asset_id}'),
  getTeacherHomepagePhoto('GET', '/api/v1/schools/{school}/teachers/{short_code}/homepage/photo'),
  getMyWikiDraftImage('GET', '/api/v1/schools/{school}/wiki/me/drafts/{id}/images/{asset_id}'),
  getMyWikiSubmissionImage('GET', '/api/v1/schools/{school}/wiki/me/submissions/{id}/images/{asset_id}'),
  getSchoolWikiRevisionImage('GET', '/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}/images/{asset_id}'),
  getUserAvatar('GET', '/api/v1/users/{username}/avatar');

  const BinaryEndpoint(this.method, this.template);
  final String method;
  final String template;
}
