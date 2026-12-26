// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_edit_context.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiEditContext _$WikiEditContextFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'can_direct_publish',
      'can_edit',
      'can_submit_review',
      'draft',
      'edit_mode',
      'markdown',
      'page_id',
      'page_revision',
      'pending',
      'protection',
      'revision',
    ],
    requiredKeys: const [
      'can_direct_publish',
      'can_edit',
      'can_submit_review',
      'edit_mode',
      'markdown',
      'page_id',
      'page_revision',
      'protection',
    ],
    disallowNullValues: const [
      'can_direct_publish',
      'can_edit',
      'can_submit_review',
      'draft',
      'edit_mode',
      'markdown',
      'page_id',
      'page_revision',
      'pending',
      'protection',
      'revision',
    ],
  );
  return WikiEditContext(
    canDirectPublish: json['can_direct_publish'] as bool,
    canEdit: json['can_edit'] as bool,
    canSubmitReview: json['can_submit_review'] as bool,
    draft: json['draft'] == null
        ? null
        : WikiDraft.fromJson(json['draft'] as Map<String, dynamic>),
    editMode: WikiEditContext._read_editMode(json['edit_mode']),
    markdown: json['markdown'] as String,
    pageId: json['page_id'] as String,
    pageRevision: WikiEditContext._read_pageRevision(json['page_revision']),
    pending: json['pending'] == null
        ? null
        : WikiSubmission.fromJson(json['pending'] as Map<String, dynamic>),
    protection: json['protection'] as String,
    revision: json['revision'] == null
        ? null
        : WikiVersion.fromJson(json['revision'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$WikiEditContextToJson(
  WikiEditContext instance,
) => <String, dynamic>{
  'can_direct_publish': instance.canDirectPublish,
  'can_edit': instance.canEdit,
  'can_submit_review': instance.canSubmitReview,
  'draft': ?instance.draft?.toJson(),
  'edit_mode': ?WikiEditContext._write_editMode(instance.editMode),
  'markdown': instance.markdown,
  'page_id': instance.pageId,
  'page_revision': ?WikiEditContext._write_pageRevision(instance.pageRevision),
  'pending': ?instance.pending?.toJson(),
  'protection': instance.protection,
  'revision': ?instance.revision?.toJson(),
};
