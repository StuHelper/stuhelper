// Generated from OpenAPI. Do not edit.
import 'generated/api.dart' show DeliveryPurpose;

enum BinaryEndpoint {
  previewManagedCommunityImage('GET', '/api/v1/admin/community/managed/{id}/images/{asset_id}/preview', DeliveryPurpose.memoryOnly),
  previewCommunityImage('GET', '/api/v1/admin/community/posts/{id}/images/{asset_id}/preview', DeliveryPurpose.memoryOnly),
  downloadAdminFeedbackAttachment('GET', '/api/v1/admin/feedback/tickets/{id}/attachments/{att_id}', DeliveryPurpose.explicitExport),
  previewPendingProfileAvatar('GET', '/api/v1/admin/profiles/{id}/pending-avatar', DeliveryPurpose.memoryOnly),
  previewAdminResourceFile('GET', '/api/v1/admin/resources/versions/{version_id}/files/{file_id}/preview', DeliveryPurpose.memoryOnly),
  previewManagedResourceFile('GET', '/api/v1/admin/resources/{id}/versions/{version_id}/files/{file_id}/preview', DeliveryPurpose.memoryOnly),
  previewAdminWikiTaskImage('GET', '/api/v1/admin/schools/{school}/wiki/tasks/{id}/images/{asset_id}', DeliveryPurpose.memoryOnly),
  previewTeacherHomepageRequestPhoto('GET', '/api/v1/admin/teacher-homepage/requests/{task_id}/photo', DeliveryPurpose.memoryOnly),
  getCommunityImage('GET', '/api/v1/community/posts/{short_code}/images/{asset_id}', DeliveryPurpose.memoryOnly),
  exportMyScheduleIcs('GET', '/api/v1/me/schedule/terms/{term_id}/calendar.ics', DeliveryPurpose.explicitExport),
  uploadPATCH('PATCH', '/api/v1/media/uploads/{id}/content', null),
  uploadPUT('PUT', '/api/v1/media/uploads/{id}/content', null),
  downloadResourceFile('GET', '/api/v1/resources/{short_code}/files/{file_id}/download', DeliveryPurpose.explicitExport),
  previewResourceFile('GET', '/api/v1/resources/{short_code}/files/{file_id}/preview', DeliveryPurpose.memoryOnly),
  downloadResourcePackage('GET', '/api/v1/schools/{school}/resources/packages/{id}/download', DeliveryPurpose.explicitExport),
  getTeacherHomepageBodyImage('GET', '/api/v1/schools/{school}/teachers/{short_code}/homepage/images/{asset_id}', DeliveryPurpose.memoryOnly),
  getTeacherHomepagePhoto('GET', '/api/v1/schools/{school}/teachers/{short_code}/homepage/photo', DeliveryPurpose.memoryOnly),
  getMyWikiDraftImage('GET', '/api/v1/schools/{school}/wiki/me/drafts/{id}/images/{asset_id}', DeliveryPurpose.memoryOnly),
  getMyWikiSubmissionImage('GET', '/api/v1/schools/{school}/wiki/me/submissions/{id}/images/{asset_id}', DeliveryPurpose.memoryOnly),
  getSchoolWikiRevisionImage('GET', '/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}/images/{asset_id}', DeliveryPurpose.memoryOnly),
  getUserAvatar('GET', '/api/v1/users/{username}/avatar', DeliveryPurpose.publicCacheable);

  const BinaryEndpoint(this.method, this.template, this.deliveryPurpose);
  final DeliveryPurpose? deliveryPurpose;
  final String method;
  final String template;
}
